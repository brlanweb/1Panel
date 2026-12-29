package router

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/api/v2/helper"
	baseRepo "github.com/1Panel-dev/1Panel/core/app/repo"
	"github.com/1Panel-dev/1Panel/core/app/service"
	"github.com/1Panel-dev/1Panel/core/cmd/server/res"
	"github.com/1Panel-dev/1Panel/core/constant"
	"github.com/1Panel-dev/1Panel/core/global"
	"github.com/1Panel-dev/1Panel/core/init/proxy"
	psessionUtils "github.com/1Panel-dev/1Panel/core/init/session/psession"
	"github.com/1Panel-dev/1Panel/core/middleware"
	rou "github.com/1Panel-dev/1Panel/core/router"
	"github.com/1Panel-dev/1Panel/core/utils/clusteraccess"
	"github.com/1Panel-dev/1Panel/core/utils/mcpapi"
	"github.com/1Panel-dev/1Panel/core/utils/req_helper/proxy_local"
	terminalsession "github.com/1Panel-dev/1Panel/core/utils/terminal_session"
	"github.com/1Panel-dev/1Panel/core/utils/xpack"
	"github.com/1Panel-dev/1Panel/core/utils/xpack/providers"
	"github.com/gin-gonic/gin"
)

var errInternalOnlyAgentEndpoint = errors.New("internal agent endpoint cannot be proxied")

var loadLocalTerminalCapabilities = func(ctx context.Context) (interface{}, error) {
	return proxy_local.NewLocalClientWithContext(ctx, terminalsession.CapabilityPath, http.MethodGet, nil, nil, 5*time.Second)
}

type agentProxyPolicy struct {
	clear func(*http.Request)
	grant func(*gin.Context, bool)
}

func Proxy(policies ...agentProxyPolicy) gin.HandlerFunc {
	policies = append([]agentProxyPolicy(nil), policies...)
	return func(c *gin.Context) {
		// Older agents may still recognize this retired authorization header.
		c.Request.Header.Del("X-Panel-Language-Command")
		c.Request.Header.Del("X-1Panel-VM-Limit")
		terminalsession.ClearForwardedHeaders(c)
		mcpapi.ClearForwardedHeaders(c.Request.Header)
		for _, policy := range policies {
			if policy.clear != nil {
				policy.clear(c.Request)
			}
		}
		if mcpapi.HasIdentity(c.Request) && !mcpapi.IsRequest(c.Request) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		var authenticatedNode string
		if _, owner, ok := mcpapi.Identity(c.Request); ok {
			nodeID, _ := mcpapi.NodeID(c.Request)
			provider, supported := xpack.AuthProvider.(providers.MCPAPIAuthorizer)
			if !c.GetBool("MCP_API_AUTH") || !supported || provider.AuthorizeMCPAPI(owner, nodeID, c.Request.Method, c.Request.URL.Path) != nil {
				c.AbortWithStatus(http.StatusForbidden)
				return
			}
			nodeName := "local"
			if nodeProvider, supported := xpack.AuthProvider.(providers.MCPNodeProvider); supported {
				node, err := nodeProvider.ResolveMCPNode(owner, nodeID)
				if err != nil || node.ID != nodeID || node.IsLocal != (nodeID == "local") || node.IsLocal != (node.Name == "local") || node.Name == "" {
					c.AbortWithStatus(http.StatusForbidden)
					return
				}
				nodeName = node.Name
			} else if nodeID != "local" {
				c.AbortWithStatus(http.StatusForbidden)
				return
			}
			c.Request.Header.Set("CurrentNode", url.QueryEscape(nodeName))
			authenticatedNode = nodeName
			mcpapi.SetForwardedHeaders(c.Request.Header, c.Request)
		}
		reqPath := c.Request.URL.Path
		if (isNodeScopedCoreAPI(reqPath) || isExplicitNodeCoreAPI(c, reqPath)) && !mcpapi.HasIdentity(c.Request) {
			if proxyNodeScopedCoreAPI(c) {
				return
			}
		}
		if !middleware.ShouldProxyToAgent(reqPath) {
			c.Next()
			return
		}
		var nodeItem string
		queryNode := c.Query("operateNode")
		if queryNode != "" && queryNode != "undefined" {
			nodeItem = queryNode
		} else {
			nodeItem = c.Request.Header.Get("CurrentNode")
		}
		currentNode, err := url.QueryUnescape(nodeItem)
		if err != nil {
			helper.ErrorWithDetail(c, http.StatusBadRequest, "ErrProxy", err)
			return
		}
		useLocalAgent := currentNode == "local" || len(currentNode) == 0
		if nodeID, ok := mcpapi.NodeID(c.Request); ok {
			useLocalAgent = nodeID == "local"
		}
		// Terminal follows node switching through the cluster proxy: the
		// browser opens the websocket against the master, the master
		// forwards the upgrade to the selected node with its stored API
		// Key, and the remote panel validates the key and hands the
		// terminal a 90s authorization lease for its own agent
		// (terminal_session lease capability). If the remote agent is too
		// old to support API-key leases, the remote panel answers
		// ErrAPIKeyTerminalUpgradeRequired and the terminal drawer shows
		// that instead of pretending to be connected. Local terminals
		// keep working exactly as before (useLocalAgent below).

		apiReq := c.GetBool("API_AUTH")
		terminalRevalidate := c.Query("terminalRevalidate") == "1" && isTerminalRevalidationEndpoint(reqPath)

		if !apiReq && !isLocalAPI(reqPath) && !middleware.IsPublicFileShareAPI(reqPath) && !checkSession(c, !terminalRevalidate) {
			data, _ := res.ErrorMsg.ReadFile("html/401.html")
			c.Data(401, "text/html; charset=utf-8", data)
			c.Abort()
			return
		}

		if userName := middleware.LoadOperationUser(c); userName != "" {
			c.Request.Header.Set("X-Panel-User", url.QueryEscape(userName))
		}
		if identity, ok := terminalsession.FromContext(c); ok {
			terminalsession.SetForwardedHeaders(c, identity)
		}

		if isInternalOnlyAgentEndpoint(reqPath) {
			helper.ErrorWithDetail(c, http.StatusForbidden, "ErrProxy", errInternalOnlyAgentEndpoint)
			return
		}
		if useLocalAgent && rou.InterceptClusterBackupAlertLogs(c) {
			c.Abort()
			return
		}
		for _, policy := range policies {
			if policy.grant != nil {
				policy.grant(c, useLocalAgent)
				if c.IsAborted() {
					return
				}
			}
		}
		passwordNode := currentNode
		if authenticatedNode != "" {
			passwordNode = authenticatedNode
		}
		if rou.InterceptClusterDatabasePassword(c, passwordNode) {
			c.Abort()
			return
		}

		if authorizer, ok := xpack.AuthProvider.(clusteraccess.Authorizer); ok {
			if err := clusteraccess.PrepareParameterResponse(c, currentNode, authorizer); err != nil {
				helper.BadRequest(c, err)
				return
			}
		}

		if reqPath == "/api/v2/vms" || strings.HasPrefix(reqPath, "/api/v2/vms/") {
			c.Request.Header.Set("X-1Panel-VM-Limit", strconv.Itoa(xpack.VMCountLimit(c)))
		}

		if reqPath == "/api/v2/hosts/terminal/local" && useLocalAgent {
			proxyLocalAgent(c)
			return
		}

		if !strings.HasPrefix(reqPath, "/api/v2/core") && useLocalAgent {
			proxyLocalAgent(c)
			return
		}
		if !useLocalAgent {
			// Core APIs are always served by the master panel itself:
			// cluster management, panel settings, login and every other
			// /api/v2/core/* handler are master-local by construction.
			if strings.HasPrefix(reqPath, "/api/v2/core") {
				c.Next()
				return
			}
			// True node switching for registered panel nodes: forward the
			// request to the node with its stored Legacy API Key. Unknown
			// names fall through to the xpack provider below (previous
			// behaviour) instead of failing here.
			if service.NewIClusterNodeService().ProxyRequest(c.Writer, c.Request, currentNode, isClusterProxyAdmin(c)) {
				c.Abort()
				return
			}
			if isTerminalRequest(reqPath) {
				// Unknown node name: fail loudly instead of falling through
				// to the xpack stub, which would leave a websocket upgrade
				// hanging on a route that does not exist.
				helper.ErrorWithDetail(c, http.StatusBadGateway, "ErrProxy", fmt.Errorf("node %q is not a registered cluster node", currentNode))
				return
			}
		}
		xpack.MultiNodeProvider.Proxy(c, currentNode)
		c.Abort()
	}
}

// nodeScopedCorePrefixes are core (/api/v2/core/*) APIs that describe the
// panel itself rather than the cluster: its own operation / login logs,
// panel settings and upgrade, public backup accounts and the core runtime
// diagnostics. A panel that does not aggregate the cluster must show the
// switched-to server here, so these follow node switching exactly like the
// agent APIs do.
//
// Everything else under /api/v2/core stays on the master by construction:
// login / session / current user / API keys (auth), cluster management,
// resource sync, compute, MCP, groups, commands and the script library
// (cluster functions that already show or operate every node), and the
// terminal settings (terminal hosts live on the master).
var nodeScopedCorePrefixes = []string{
	"/api/v2/core/logs",
	"/api/v2/core/settings",
	"/api/v2/core/backups",
	"/api/v2/core/hosts/diagnostics",
}

// masterOnlyCoreSettingPrefixes are node-scoped prefixes that must keep
// answering from the master even while a node is selected: the terminal
// settings (terminal hosts live on the master) and the internal SSL reload.
var masterOnlyCoreSettingPrefixes = []string{
	"/api/v2/core/settings/terminal",
	"/api/v2/core/settings/ssl/reload",
}

// hasPathPrefix reports whether p equals prefix or is below it.
func hasPathPrefix(p, prefix string) bool {
	return p == prefix || strings.HasPrefix(p, prefix+"/")
}

func isNodeScopedCoreAPI(reqPath string) bool {
	normalizedPath := path.Clean(reqPath)
	for _, prefix := range masterOnlyCoreSettingPrefixes {
		if hasPathPrefix(normalizedPath, prefix) {
			return false
		}
	}
	for _, prefix := range nodeScopedCorePrefixes {
		if hasPathPrefix(normalizedPath, prefix) {
			return true
		}
	}
	return false
}

// explicitNodeCorePrefixes hold both master-side and node-side data and
// follow node switching only when the caller names the node explicitly
// with ?operateNode=: core groups serve the master's command / script /
// cluster-node groups, but cronjob groups belong to the panel whose agent
// runs the cronjobs.
var explicitNodeCorePrefixes = []string{
	"/api/v2/core/groups",
}

func isExplicitNodeCoreAPI(c *gin.Context, reqPath string) bool {
	node := c.Query("operateNode")
	if node == "" || node == "undefined" {
		return false
	}
	normalizedPath := path.Clean(reqPath)
	for _, prefix := range explicitNodeCorePrefixes {
		if hasPathPrefix(normalizedPath, prefix) {
			return true
		}
	}
	return false
}

// proxyNodeScopedCoreAPI forwards a node-scoped core request to the selected
// registered panel node. It returns false (leaving the request to the local
// core handlers) when no remote node is selected or the name is not a
// registered cluster node.
func proxyNodeScopedCoreAPI(c *gin.Context) bool {
	nodeItem := c.Query("operateNode")
	if nodeItem == "" || nodeItem == "undefined" {
		nodeItem = c.Request.Header.Get("CurrentNode")
	}
	currentNode, err := url.QueryUnescape(nodeItem)
	if err != nil || currentNode == "" || currentNode == "local" {
		return false
	}
	if _, err := service.NewIClusterNodeService().ResolveClusterNode(currentNode); err != nil {
		return false
	}
	if !c.GetBool("API_AUTH") && !checkSession(c, true) {
		data, _ := res.ErrorMsg.ReadFile("html/401.html")
		c.Data(401, "text/html; charset=utf-8", data)
		c.Abort()
		return true
	}
	if userName := middleware.LoadOperationUser(c); userName != "" {
		c.Request.Header.Set("X-Panel-User", url.QueryEscape(userName))
	}
	if service.NewIClusterNodeService().ProxyRequest(c.Writer, c.Request, currentNode, isClusterProxyAdmin(c)) {
		c.Abort()
		return true
	}
	return false
}

func isTerminalRevalidationEndpoint(reqPath string) bool {
	switch reqPath {
	case "/api/v2/hosts/terminal/local", "/api/v2/hosts/terminal/ssh", "/api/v2/hosts/terminal/container":
		return true
	default:
		return false
	}
}

func isInternalOnlyAgentEndpoint(reqPath string) bool {
	normalizedPath := path.Clean(reqPath)
	return normalizedPath == "/api/v2/toolbox/device/language/command" ||
		normalizedPath == "/api/v2/xpack/alert/offline/email" ||
		strings.HasPrefix(normalizedPath, "/api/v2/internal/mcp/") ||
		normalizedPath == "/api/v2/alert/cluster/rules" ||
		normalizedPath == "/api/v2/alert/cluster/report" ||
		strings.HasPrefix(normalizedPath, "/api/v2/internal/ops-report/") ||
		strings.HasPrefix(normalizedPath, "/api/v2/internal/cluster/") ||
		normalizedPath == "/api/v2/internal/integrity" ||
		strings.HasPrefix(normalizedPath, "/api/v2/internal/integrity/") ||
		normalizedPath == "/api/v2/xpack/alert/offline/webhook" ||
		normalizedPath == "/api/v2/hosts/firewall/port" ||
		normalizedPath == "/api/v2/internal/terminal/sessions/revoke" ||
		normalizedPath == terminalsession.CapabilityPath
}

func proxyLocalAgent(c *gin.Context) {
	if terminalsession.RequiresLeaseCapability(c) {
		if err := terminalsession.CheckLeaseCapability(func() (interface{}, error) { return loadLocalTerminalCapabilities(c.Request.Context()) }); err != nil {
			helper.ErrorWithDetail(c, http.StatusBadRequest, "ErrAPIKeyTerminalUpgradeRequired", nil)
			return
		}
	}
	defer func() {
		if err := recover(); err != nil && err != http.ErrAbortHandler {
			global.LOG.Debug(err)
		}
	}()
	proxy.LocalAgentProxy.ServeHTTP(c.Writer, c.Request)
	c.Abort()
}

func checkSession(c *gin.Context, refresh bool) bool {
	psession, err := global.SESSION.Get(c)
	if err != nil {
		return false
	}
	c.Set(psessionUtils.GinContextSessionUserKey, psession)
	sessionTimeout, err := baseRepo.NewISettingRepo().GetValueByKey("SessionTimeout")
	if err != nil {
		global.LOG.Errorf("get session timeout failed, err: %v", err)
		return false
	}
	lifeTime, _ := strconv.Atoi(sessionTimeout)
	if !refresh {
		return true
	}
	if _, err := global.SESSION.RefreshIfNeeded(c, psession, global.CONF.Conn.SSL == constant.StatusEnable, lifeTime); err != nil {
		global.LOG.Warnf("proxy refresh session failed, path=%s, err=%v", c.Request.URL.Path, err)
		return false
	}
	return true
}

func isLocalAPI(urlPath string) bool {
	return urlPath == "/api/v2/core/xpack/sync/ssl" ||
		urlPath == "/api/v2/core/xpack/sync/php/extensions" ||
		urlPath == "/api/v2/core/xpack/settings/search"
}

// isTerminalRequest reports whether the request opens or manages a
// terminal session. Terminal traffic follows node switching through the
// cluster proxy when the node is a registered panel node (see Proxy);
// "local" terminals are served by the master panel itself.
func isTerminalRequest(reqPath string) bool {
	return reqPath == "/api/v2/hosts/terminal" ||
		strings.HasPrefix(reqPath, "/api/v2/hosts/terminal/")
}

// isClusterProxyAdmin reports whether the current master session belongs to
// a super admin. The stored remote API key is equivalent to super admin on
// the target panel, so only master admins may operate a node through the
// cluster proxy. API-key-authenticated callers are admins by construction
// (the CoreAPIAuthMiddleware success handler sets Role ADMIN).
func isClusterProxyAdmin(c *gin.Context) bool {
	value, ok := c.Get(psessionUtils.GinContextSessionUserKey)
	if !ok {
		return false
	}
	user, ok := value.(psessionUtils.SessionUser)
	if !ok {
		return false
	}
	return user.Role == "ADMIN"
}
