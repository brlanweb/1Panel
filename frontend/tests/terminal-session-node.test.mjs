import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import ts from 'typescript';
import { nextTick, ref } from 'vue';

const source = readFileSync(new URL('../src/store/modules/terminal-session.ts', import.meta.url), 'utf8');
const apiSource = readFileSync(new URL('../src/api/modules/terminal.ts', import.meta.url), 'utf8');
const terminalView = readFileSync(new URL('../src/views/terminal/terminal/index.vue', import.meta.url), 'utf8');
const terminalComponent = readFileSync(new URL('../src/components/terminal/index.vue', import.meta.url), 'utf8');

// The store module imports pinia/i18n/axios; extract the pure factory instead
// and inject its dependencies, like the other tests in this directory.
function createState(persistent, deps) {
    const ast = ts.createSourceFile('terminal-session.ts', source, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
    const declarations = ast.statements
        .filter(ts.isVariableStatement)
        .flatMap((statement) => statement.declarationList.declarations);
    const factory = declarations.find((item) => item.name.getText(ast) === 'createTerminalSessionState');
    const constants = declarations
        .filter((item) => item.name.getText(ast).endsWith('Endpoint'))
        .map((item) => `const ${item.name.getText(ast)} = ${item.initializer.getText(ast)};`)
        .join('\n');
    const code = ts.transpileModule(
        `${constants}\nconst createTerminalSessionState = ${factory.initializer.getText(ast)};`,
        { compilerOptions: { target: ts.ScriptTarget.ESNext } },
    ).outputText;
    return new Function(
        'ref',
        'reactive',
        'shallowReactive',
        'markRaw',
        'nextTick',
        'newUUID',
        'searchTerminalSessions',
        'useGlobalStore',
        'getOperateNodeOverride',
        'i18n',
        `${code}\nreturn createTerminalSessionState(${persistent});`,
    )(
        ref,
        (value) => value,
        (value) => value,
        (value) => value,
        deps.nextTick,
        () => `key-${++deps.uuid}`,
        deps.searchTerminalSessions,
        deps.useGlobalStore,
        deps.getOperateNodeOverride,
        { global: { t: (key) => key } },
    );
}

function harness({ sessions = {}, currentNode = 'local', override = '' } = {}) {
    const queries = [];
    const accepted = [];
    let state;
    // host.vue registers each Terminal through a template ref after the
    // render tick; simulate that so open()/reconnect()/restore() find instances.
    const nextTickWithInstances = async () => {
        await nextTick();
        for (const entry of state.entries.value) {
            if (!state.instances[entry.key]) {
                state.instances[entry.key] = { acceptParams: (props) => accepted.push({ key: entry.key, ...props }) };
            }
        }
    };
    state = createState(true, {
        uuid: 0,
        nextTick: nextTickWithInstances,
        searchTerminalSessions: async (node) => {
            queries.push(node);
            return { data: sessions[node] || [] };
        },
        useGlobalStore: () => ({ currentNode: ref(currentNode) }),
        getOperateNodeOverride: () => override,
    });
    return { state, queries, accepted };
}

const localSession = (over = {}) => ({
    id: 's-local',
    kind: 'local',
    title: 'localhost',
    hostId: 0,
    persistent: true,
    attached: false,
    ...over,
});

test('open() keeps an explicit remote node and hands it to the terminal', async () => {
    const { state, accepted } = harness();
    await state.open({ title: '荷兰02', wsID: 0, nodeName: '荷兰02' });

    assert.equal(state.entries.value[0].nodeName, '荷兰02');
    assert.equal(accepted[0].node, '荷兰02');
    assert.equal(accepted[0].endpoint, '/api/v2/hosts/terminal/local');
});

test('open() defaults to master-local when no node is given', async () => {
    const { state, accepted } = harness();
    await state.open({ title: 'localhost', wsID: 0 });

    assert.equal(state.entries.value[0].nodeName, 'local');
    assert.equal(accepted[0].node, 'local');
});

test('SSH host sessions stay on master-local', async () => {
    const { state, accepted } = harness();
    await state.open({ title: 'host', wsID: 7 });

    assert.equal(state.entries.value[0].nodeName, 'local');
    assert.equal(accepted[0].endpoint, '/api/v2/hosts/terminal/ssh');
    assert.ok(accepted[0].args.includes('id=7'));
});

test('manual reconnect reuses the entry node instead of a polluted args', async () => {
    const { state, accepted } = harness();
    await state.open({ title: '荷兰02', wsID: 0, nodeName: '荷兰02' });
    accepted.length = 0;

    await state.reconnect(state.entries.value[0].key, 'boom', 'cd /tmp');

    assert.equal(accepted.length, 1);
    assert.equal(accepted[0].node, '荷兰02');
    assert.equal(accepted[0].error, 'boom');
    assert.equal(accepted[0].initCmd, 'cd /tmp');
});

test('restore() binds remote sessions to the node that returned them', async () => {
    const { state, queries, accepted } = harness({
        currentNode: '荷兰02',
        sessions: {
            荷兰02: [localSession({ id: 'remote-1', title: '荷兰02' })],
            local: [localSession({ id: 'master-1', title: 'master' })],
        },
    });
    await state.restore();

    assert.deepEqual(queries, ['荷兰02', 'local']);
    const byTitle = Object.fromEntries(state.entries.value.map((e) => [e.title, e]));
    assert.equal(byTitle['荷兰02'].nodeName, '荷兰02');
    assert.equal(byTitle.master.nodeName, 'local');
    assert.deepEqual(
        accepted.map((p) => [p.node, p.sessionId]),
        [
            ['荷兰02', 'remote-1'],
            ['local', 'master-1'],
        ],
    );
});

test('restore() honours the operate-node override as the effective node', async () => {
    const { state, queries } = harness({
        currentNode: '硅谷主节点',
        override: '荷兰02',
        sessions: { 荷兰02: [], local: [] },
    });
    await state.restore();

    assert.deepEqual(queries, ['荷兰02', 'local']);
});

test('restore() queries master only when already on master-local', async () => {
    const { state, queries } = harness({ currentNode: 'local', sessions: { local: [] } });
    await state.restore();

    assert.deepEqual(queries, ['local']);
});

test('restore() binds master SSH sessions to local and skips remote host ids', async () => {
    const { state } = harness({
        currentNode: '荷兰02',
        sessions: {
            荷兰02: [localSession({ id: 'remote-ssh', kind: 'ssh', hostId: 5 })],
            local: [localSession({ id: 'master-ssh', kind: 'ssh', hostId: 9 })],
        },
    });
    await state.restore();

    assert.deepEqual(
        state.entries.value.map((e) => [e.wsID, e.nodeName]),
        [[9, 'local']],
    );
});

test('searchTerminalSessions takes a node name, not a boolean', () => {
    assert.match(apiSource, /searchTerminalSessions = \(nodeName\?: string\)/);
    assert.match(apiSource, /CurrentNode: nodeName/);
    assert.doesNotMatch(apiSource, /searchTerminalSessions = \(localNode: boolean\)/);
});

test('terminal page reconnect no longer parses operateNode from args', () => {
    assert.match(terminalView, /testLocalConn\(item\.nodeName\)/);
    assert.doesNotMatch(terminalView, /new URLSearchParams\(item\.args\)/);
});

test('terminal component overwrites operateNode from the acceptParams node', () => {
    assert.match(terminalComponent, /params\.set\('operateNode', wsNode\.value \|\| 'local'\)/);
    assert.match(terminalComponent, /wsNode\.value = props\.node \|\| ''/);
});
