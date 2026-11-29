import { Group } from '../interface/group';
import http from '@/api';
import { GlobalStore } from '@/store';
import { isRemotePanelNode } from '@/utils/node';

// Core groups are master data (commands, scripts, cluster nodes) except the
// cronjob groups, which belong to the panel that runs the cronjobs: on a
// registered panel node they must be read from / written to that node.
const groupNodeQuery = (type?: string) => {
    if (type !== 'cronjob' || !isRemotePanelNode()) {
        return '';
    }
    return `?operateNode=${encodeURIComponent(GlobalStore().currentNode)}`;
};

export const getGroupList = (type: string) => {
    return http.post<Array<Group.GroupInfo>>(`/core/groups/search${groupNodeQuery(type)}`, { type: type });
};
export const createGroup = (params: Group.GroupCreate) => {
    return http.post<Group.GroupCreate>(`/core/groups${groupNodeQuery(params.type)}`, params);
};
export const updateGroup = (params: Group.GroupUpdate) => {
    return http.post(`/core/groups/update${groupNodeQuery(params.type)}`, params);
};
export const deleteGroup = (id: number, type?: string) => {
    return http.post(`/core/groups/del${groupNodeQuery(type)}`, { id: id });
};

export const getAgentGroupList = (type: string, nodeName?: string) => {
    return http.post<Array<Group.GroupInfo>>(
        `/groups/search`,
        { type: type },
        undefined,
        nodeName ? { CurrentNode: nodeName } : undefined,
    );
};
export const createAgentGroup = (params: Group.GroupCreate) => {
    return http.post<Group.GroupCreate>(`/groups`, params);
};
export const updateAgentGroup = (params: Group.GroupUpdate) => {
    return http.post(`/groups/update`, params);
};
export const deleteAgentGroup = (id: number) => {
    return http.post(`/groups/del`, { id: id });
};
