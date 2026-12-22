// One test per rule of the build workflow's resume, ordering, refusals, blocks and choices. Each runs the
// workflow against the fake run environment, once or twice (the re-run).
var FAILED = []
function eq(name, got, want) {
  if (JSON.stringify(got) !== JSON.stringify(want)) FAILED.push(name + ': got ' + JSON.stringify(got) + ', want ' + JSON.stringify(want))
}
function has(c) { return CALLS.indexOf(c) >= 0 }
function brief(id, wave, files) { return { id: id, wave: wave, title: 't', brief: 'do ' + id, model: 'sonnet', test: 't', bounds: { symbols: [], helperFiles: [], packages: [], files: files } } }
// a brief bounded by symbols, each given as [name, op]
function symBrief(id, wave, symbols, files) { var b = brief(id, wave, files); b.bounds.symbols = symbols.map(function (y) { return { name: y[0], op: y[1] } }); return b }
// the latest run log line of task_A's brief in a round, and task_A's first planning line
function lineOf(id, round) { return latestLog('brief').filter(function (l) { return l.task === 'task_A' && l.id === id && l.round === (round || 0) }).pop() || {} }
function planLineOf() { return latestLog('planner').filter(function (l) { return l.task === 'task_A' && l.what === 'plan' })[0] || {} }
// task_A's planner line for fix round n
function fixPlanLineOf(n) { return latestLog('planner').filter(function (l) { return l.task === 'task_A' && l.what === 'fix plan ' + n })[0] || {} }
function symbolsOf(id, round) { return ((lineOf(id, round).bounds || {}).symbols || []).map(function (y) { return y.name + ' (' + y.op + ')' }) }
// the files on a prompt's 'Derived from your bounds' line, or '' when it has none
function derivedOf(label) { var m = (PROMPTS[label] || '').match(/Derived from your bounds \(call sites and golden files your changes reach; you may change them too\): (.*)/); return m ? m[1] : '' }
// task_A with a change contract whose wave 1 brief B1 fails its gate and its restart and is re-cut
function recutCase(first, recut) {
  CONTRACTOF.task_A = 'plan_a'
  PLANS.task_A = [brief('B0', 0, ['f0']), symBrief('B1', 1, first, ['f1'])]
  GATE['task_A B1 gate test'] = [gateFails('TestOne fails'), gateFails('TestOne fails'), { ok: true, problem: '', passed: true, failures: [], changed: [] }]
  RECUT['task_A B1 recut'] = { ok: true, problem: '', cut: true, reason: 'split it', brief: symBrief('B1', 1, recut, ['f1']) }
}
var FIX = DEFAULT_TOOLS.concat([{ name: 'tidy', role: 'fixer', command: 'run-tidy' }])
var A1 = ['base', 'task_A B1', 'task_A B2']

function runLog(kind) { return (FS[RF + '/run-log.jsonl'] || []).filter(function (l) { return l.kind === kind }) }
// the last line of each key, as the end-of-run list reads the log: a line logged again with its usage replaces the earlier one
function latestLog(kind) {
  var m = {}, order = []
  runLog(kind).forEach(function (l) { var k = [l.task, l.round, l.id, l.what].join('|'); if (!(k in m)) order.push(k); m[k] = l })
  return order.map(function (k) { return m[k] })
}
// how task id's latest run log line says it ended
function endedOf(id) { return (latestLog('task').filter(function (l) { return l.task === id })[0] || {}).ended }
// the change task_A's review of a round was saved with
function reviewChange(round) { return (FS[tf('task_A', 1) + '/round-' + round + '/review/input.json'] || {}).change }
// every file the commits of a saved wave record list
function filesIn(path) { return ((FS[path] || {}).commits || []).reduce(function (a, c) { return a.concat(c.files) }, []) }
var CLEAN = "git -C '/ws/.worktrees/R' cherry-pick --abort 2>/dev/null; git -C '/ws/.worktrees/R' revert --abort 2>/dev/null; git -C '/ws/.worktrees/R' merge --abort 2>/dev/null; git -C '/ws/.worktrees/R' reset -q --hard HEAD && git -C '/ws/.worktrees/R' clean -fdq && git -C '/ws/.worktrees/R' rev-parse HEAD"
function endOfRun() { return FS[RF + '/end-of-run.md'] || '' }
function wellFormed(l) { return typeof l.ended === 'string' && l.ended !== '' && !!l.cost && typeof l.cost.model === 'string' && l.cost.agents >= 1 }

// the named brief's output and the drift on the latest run log line of task_A's brief
function outOf(id) { return FS[tf('task_A', 1) + '/waves/briefs/' + id + '/output.json'] || {} }
function driftOf(id) { var l = latestLog('brief').filter(function (x) { return x.task === 'task_A' && x.id === id }).pop() || {}; return l.drift || {} }
// the row for a brief in the reviewer's prompt, or '' when it has none
function rowOf(label, id) { return (PROMPTS[label] || '').split('\n').filter(function (l) { return l.indexOf('- brief ' + id + ' (') === 0 })[0] || '' }
function apiChanged(changed) { return { ok: true, problem: '', passed: true, failures: [], changed: changed } }
function gateFails(text) { return { ok: true, problem: '', passed: false, failures: [{ files: ['f2'], text: text }], changed: [] } }

var TESTS = {
  'a reviewer that sets ok false with findings sends them to a fix round, not a stopped run': async function () {
    CHOICES['task_A review 1 result'] = { ok: false, problem: 'not acceptable', verdict: 'needs changes', findings: ['f-one'], deferred: [] }
    var r = await runOnce()
    eq('fix planned', has('task_A fix plan 1') && has('task_A fix 1 F1'), true)
    eq('next task built', has('task_B B1'), true)
    eq('no block', r.blocked, [])
  },
  'a reviewer that sets ok false with no findings has its problem fixed as a finding': async function () {
    CHOICES['task_A review 1 result'] = { ok: false, problem: 'the feature is missing', verdict: 'not acceptable', findings: [], deferred: [] }
    await runOnce()
    eq('problem planned', has('task_A fix plan 1') && /the feature is missing/.test(PROMPTS['task_A fix plan 1']), true)
  },
  'a review step that fails with no verdict still stops its task, not the pass': async function () {
    FAIL['task_A review 1'] = true
    await runOnce()
    eq('no fix plan', has('task_A fix plan 1'), false)
    eq('next task built', has('task_B B1'), true)
  },
  'saving a stage runs one command the workflow wrote, and keeps quotes in the JSON': async function () {
    CHOICES['task_A review 1 findings'] = ["it's broken"]
    await runOnce()
    var L = 'record round-1/review'
    var lines = PROMPTS[L].split('\n')
    eq('one command', lines[lines.length - 1].indexOf('mkdir -p ') === 0, true)
    eq('runs nothing else', /run no other command/.test(PROMPTS[L]), true)
    eq('quote kept', FS[tf('task_A', 1) + '/round-1/review/output.json'].findings, ["it's broken"])
  },
  'saving the run log runs one command the workflow wrote, and keeps quotes in its lines': async function () {
    CHOICES['task_A review 1 findings'] = ["it's broken"]
    await runOnce()
    eq('one command', PROMPTS['save run log'].split('\n').pop().indexOf("printf '%s\\n' ") === 0, true)
    eq('quote kept', JSON.stringify(FS[RF + '/run-log.jsonl']).indexOf("it's broken") >= 0, true)
  },
  'the scorecard line is dated from the pass start the skill passes in': async function () {
    ARGS.efficiencyNotes = '/ws/notes.md'
    try {
      await runOnce()
      eq('dated', FS['/ws/notes.md'][0].indexOf('2026-01-02 R ') === 0, true)
    } finally { delete ARGS.efficiencyNotes }
  },
  'a run started from a workspace worktree writes its records there and saves nothing inside it': async function () {
    var was = ARGS.workspace
    ARGS.workspace = '/wt'
    try {
      await runOnce()
      var told = []
      Object.keys(PROMPTS).forEach(function (l) { (PROMPTS[l].match(/LOREMASON_WORKSPACE=\S+?[.\s]/g) || []).forEach(function (m) { told.push(m.slice('LOREMASON_WORKSPACE='.length, -1)) }) })
      eq('mason told the workspace', told.length > 0, true)
      eq('only the starting worktree', told.filter(function (w, i) { return told.indexOf(w) === i }), ['/wt'])
      eq('nothing saved inside the starting worktree', Object.keys(PROMPTS).filter(function (l) { return PROMPTS[l].indexOf('/wt/') >= 0 }), [])
    } finally { ARGS.workspace = was }
  },
  'a run started from the main checkout writes its records there': async function () {
    await runOnce()
    var told = []
    Object.keys(PROMPTS).forEach(function (l) { (PROMPTS[l].match(/LOREMASON_WORKSPACE=\S+?[.\s]/g) || []).forEach(function (m) { told.push(m.slice('LOREMASON_WORKSPACE='.length, -1)) }) })
    eq('mason told the workspace', told.length > 0, true)
    eq('only the main checkout', told.filter(function (w, i) { return told.indexOf(w) === i }), ['/ws'])
  },
  'brief and planner lines carry the turns and tokens their agents used': async function () {
    USAGE['task_A B1'] = { turns: 7, output: 300 }
    USAGE['task_A plan'] = { turns: 4, output: 900 }
    var r = await runOnce()
    eq('finished', r.finished, true)
    var b1 = latestLog('brief').filter(function (l) { return l.task === 'task_A' && l.id === 'B1' })[0]
    eq('brief turns', b1.turns, 7)
    eq('brief tokens', b1.tokens, { input: 10, cacheCreation: 0, cacheRead: 5, output: 300 })
    var pl = latestLog('planner').filter(function (l) { return l.task === 'task_A' })[0]
    eq('planner turns', pl.turns, 4)
    eq('planner tokens output', pl.tokens.output, 900)
    var u = runLog('usage')
    eq('one usage line', u.length, 1)
    eq('usage counts agents', u[0].agents > 0 && u[0].notAvailable === 0, true)
  },
  'a brief whose restart ran sums the turns of both its agents': async function () {
    FAIL['task_A B1'] = true
    USAGE['task_A B1'] = { turns: 3, output: 10 }
    USAGE['task_A B1 restart'] = { turns: 5, output: 20 }
    await runOnce()
    var b1 = latestLog('brief').filter(function (l) { return l.task === 'task_A' && l.id === 'B1' })[0]
    eq('restarted', b1.restarts, 1)
    eq('turns summed', b1.turns, 8)
    eq('output summed', b1.tokens.output, 30)
  },
  'the scorecard gives turns per brief and the planner share of output tokens': async function () {
    USAGE['task_A B1'] = { turns: 2 }
    USAGE['task_A B2'] = { turns: 9 }
    USAGE['task_B B1'] = { turns: 4 }
    USAGE['task_B B2'] = { turns: 6 }
    USAGE['task_C B1'] = { turns: 1 }
    USAGE['task_C B2'] = { turns: 5 }
    ARGS.efficiencyNotes = '/ws/notes.md'
    try {
      await runOnce()
      var total = runLog('usage')[0].tokens.output
      var planner = latestLog('planner').concat(latestLog('contract-drafter')).reduce(function (a, l) { return a + l.tokens.output }, 0)
      eq('drafters counted', latestLog('contract-drafter').length > 0 && latestLog('contract-drafter').every(function (l) { return typeof l.tokens.output === 'number' }), true)
      var share = Math.round(planner * 1000 / total) / 10
      eq('turns', endOfRun().indexOf('- Turns per brief: median 4.5, longest 9 (task_A B2)\n') >= 0, true)
      eq('share', endOfRun().indexOf('- Planner share of output tokens: ' + share + '% (' + planner + ' of ' + total + ')\n') >= 0, true)
      eq('share below whole', planner > 0 && planner < total, true)
      var line = FS['/ws/notes.md'][0]
      eq('notes line', line.indexOf('; turns per brief median 4.5, longest 9 (task_A B2); planner share ' + share + '% (') >= 0, true)
    } finally { delete ARGS.efficiencyNotes }
  },
  'an agent whose transcript cannot be read shows not available and the run goes on': async function () {
    USAGE['task_A B1'] = false
    USAGE['task_B plan'] = false
    var r = await runOnce()
    eq('finished', r.finished, true)
    var b1 = latestLog('brief').filter(function (l) { return l.task === 'task_A' && l.id === 'B1' })[0]
    eq('brief not available', [b1.turns, b1.tokens], ['not available', 'not available'])
    var pb = latestLog('planner').filter(function (l) { return l.task === 'task_B' })[0]
    eq('planner not available', pb.turns, 'not available')
    eq('others read', typeof latestLog('brief')[1].turns, 'number')
    eq('usage counts it', runLog('usage')[0].notAvailable, 2)
    eq('turns skip it', endOfRun().indexOf('- Turns per brief: median 2, longest 2 (task_A B2), not available for 1\n') >= 0, true)
  },
  'when the run usage is not found or its step fails every line is not available and the run goes on': async function () {
    USAGE.notFound = true
    var r = await runOnce()
    eq('finished', r.finished, true)
    eq('briefs', latestLog('brief').map(function (l) { return l.turns }), ['not available', 'not available', 'not available', 'not available', 'not available', 'not available'])
    eq('usage line', runLog('usage')[0].tokens, 'not available')
    eq('scorecard', endOfRun().indexOf('- Turns per brief: not available\n- Planner share of output tokens: not available\n') >= 0, true)
    reset()
    USAGE.fail = true
    var r2 = await runOnce()
    eq('finished after a failed step', r2.finished, true)
    eq('lines not available', latestLog('planner').every(function (l) { return l.turns === 'not available' }), true)
  },
  'a complete run builds every task in build order and finishes': async function () {
    var r = await runOnce()
    eq('finished', r.finished, true)
    eq('git', GIT.filter(function (c) { return / B\d$/.test(c) }), ['task_A B1', 'task_A B2', 'task_B B1', 'task_B B2', 'task_C B1', 'task_C B2'])
    eq('review covers only its task', REVIEWED['task_B review 1'], ['task_B B1', 'task_B B2'])
  },
  'a contract task brief prompt lists each symbol with its operation, its helper file and its package': async function () {
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [{ id: 'B1', wave: 0, title: 't', brief: 'do 1', model: 'sonnet', test: 'go test ./x', bounds: { symbols: [{ name: 'Foo', op: 'add' }, { name: 'Bar', op: 'change signature' }], helperFiles: ['x/h.go'], packages: ['x/pkg'], files: ['x/a.go'] } }]
    await runOnce()
    var p = PROMPTS['task_A B1']
    eq('symbols', has('task_A coverage') && p.indexOf('- Foo (add)\n- Bar (change signature)') >= 0, true)
    eq('helper', p.indexOf('Files where you may add new unexported helpers: x/h.go') >= 0, true)
    eq('package', p.indexOf('Packages you may move (both folders of each move, source and destination): x/pkg') >= 0, true)
    eq('files', p.indexOf('Files you may change: x/a.go') >= 0, true)
  },
  'a symbol with an operation outside the four fails the plan': async function () {
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [{ id: 'B1', wave: 0, title: 't', brief: 'do 1', model: 'sonnet', test: 't', bounds: { symbols: [{ name: 'Foo', op: 'edit' }], helperFiles: [], packages: [], files: ['f1'] } }]
    var r = await runOnce()
    eq('finished', r.finished, false)
    eq('no brief built', has('task_A B1'), false)
    eq('saved plan problem', FS[tf('task_A', 1) + '/plan/output.json'].problem, "brief B1: symbol Foo has operation 'edit', not one of add, change body, change signature or remove")
  },
  'a task with no change contract is bounded by files alone even when the planner gave symbols': async function () {
    PLANS.task_A = [{ id: 'B1', wave: 1, title: 't', brief: 'do 1', model: 'sonnet', test: 't', bounds: { symbols: [{ name: 'Foo', op: 'add' }], helperFiles: ['h.go'], packages: ['pk'], files: ['f1'] } }]
    await runOnce()
    eq('no coverage step', has('task_A coverage'), false)
    eq('files only', PROMPTS['task_A B1'].indexOf('Bounds (files only): the files you may change: f1') >= 0, true)
    eq('no symbols', PROMPTS['task_A B1'].indexOf('Foo') < 0, true)
    eq('saved bounds', FS[tf('task_A', 1) + '/plan/output.json'].briefs[0].bounds, { symbols: [], helperFiles: [], packages: [], files: ['f1'] })
  },
  'a brief no toolset covers keeps its symbols, helper files and packages': async function () {
    CONTRACTOF.task_A = 'plan_a'
    UNCOVERED.task_A = ['B2']
    var bounds = { symbols: [{ name: 'Foo', op: 'add' }], helperFiles: ['h2'], packages: ['p2'], files: ['f2'] }
    PLANS.task_A = [brief('B0', 0, ['f0']), { id: 'B2', wave: 1, title: 't', brief: 'do 2', model: 'sonnet', test: 't', bounds: bounds }]
    await runOnce()
    eq('line bounds', lineOf('B2').bounds, bounds)
    var p = PROMPTS['task_A B2']
    eq('symbol', p.indexOf('- Foo (add)') >= 0, true)
    eq('helper', p.indexOf('Files where you may add new unexported helpers: h2') >= 0, true)
    eq('not files only', p.indexOf('Bounds (files only)') < 0, true)
    eq('planner told', PROMPTS['task_A plan'].indexOf('bounded by symbols whether or not a toolset covers its files') >= 0, true)
  },
  'a brief no toolset covers that re-signs a symbol gets call sites worked out from the code': async function () {
    CONTRACTOF.task_A = 'plan_a'
    UNCOVERED.task_A = ['B1']
    PLANS.task_A = [brief('B0', 0, ['f0']), symBrief('B1', 1, [['Foo', 'change signature']], ['f1'])]
    DERIVED['task_A B1'] = { callSites: ['c.go'], goldenFiles: [] }
    await runOnce()
    var d = PROMPTS['task_A B1 derive'] || ''
    eq('symbol', d.indexOf('- Foo (change signature)') >= 0, true)
    eq('uncovered', d.indexOf('No listed toolset covers its files') >= 0, true)
    eq('from the code', d.indexOf('from the code itself') >= 0, true)
    eq('derived', derivedOf('task_A B1'), 'c.go')
  },
  'a brief no toolset covers that removes a symbol gets call sites worked out from the code': async function () {
    CONTRACTOF.task_A = 'plan_a'
    UNCOVERED.task_A = ['B1']
    PLANS.task_A = [brief('B0', 0, ['f0']), symBrief('B1', 1, [['Foo', 'remove']], ['f1'])]
    DERIVED['task_A B1'] = { callSites: ['c.go'], goldenFiles: [] }
    await runOnce()
    var d = PROMPTS['task_A B1 derive'] || ''
    eq('symbol', d.indexOf('- Foo (remove)') >= 0, true)
    eq('uncovered', d.indexOf('No listed toolset covers its files') >= 0, true)
    eq('from the code', d.indexOf('from the code itself') >= 0, true)
    eq('derived', derivedOf('task_A B1'), 'c.go')
  },
  'a brief mixing covered and uncovered files is told to take callers from a table and work out the rest from the code': async function () {
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [brief('B0', 0, ['f0']), symBrief('B1', 1, [['p.Foo', 'remove'], ['build.bar', 'remove']], ['p/a.go', 'w/b.js'])]
    DERIVED['task_A B1'] = { callSites: ['p/c.go', 'w/c.js'], goldenFiles: [] }
    await runOnce()
    var d = PROMPTS['task_A B1 derive'] || ''
    eq('symbols', d.indexOf('- p.Foo (remove)\n- build.bar (remove)') >= 0, true)
    eq('rest from the code', d.indexOf('work out the callers of a symbol neither table holds (one in a file no listed toolset covers) from the code itself') >= 0, true)
    eq('derived', derivedOf('task_A B1'), 'p/c.go, w/c.js')
  },
  'a brief whose files hold no symbols is bounded by its files': async function () {
    CONTRACTOF.task_A = 'plan_a'
    UNCOVERED.task_A = ['B2']
    PLANS.task_A = [brief('B0', 0, ['f0']), brief('B2', 1, ['plugins/x/agents/a.md'])]
    await runOnce()
    eq('line bounds', lineOf('B2').bounds, { symbols: [], helperFiles: [], packages: [], files: ['plugins/x/agents/a.md'] })
    eq('files only', (PROMPTS['task_A B2'] || '').indexOf('Bounds (files only)') >= 0, true)
    eq('no derive call', has('task_A B2 derive'), false)
  },
  'an uncovered brief that only adds a symbol and changes another\'s body gets no call sites': async function () {
    CONTRACTOF.task_A = 'plan_a'
    UNCOVERED.task_A = ['B2']
    PLANS.task_A = [brief('B0', 0, ['f0']), symBrief('B2', 1, [['Foo', 'add'], ['Bar', 'change body']], ['f2'])]
    await runOnce()
    eq('no derive call', has('task_A B2 derive'), false)
    eq('files', PROMPTS['task_A B2'].indexOf('Files you may change: f2') >= 0, true)
    eq('no derived line', PROMPTS['task_A B2'].indexOf('Derived from your bounds') < 0, true)
  },
  'a failed coverage step keeps each brief\'s symbols, logs why and works out call sites from the code': async function () {
    CONTRACTOF.task_A = 'plan_a'
    FAIL['task_A coverage'] = true
    PLANS.task_A = [brief('B0', 0, ['f0']), symBrief('B1', 1, [['Foo', 'remove']], ['f1'])]
    DERIVED['task_A B1'] = { callSites: ['c.go'], goldenFiles: [] }
    await runOnce()
    eq('log', LOG.indexOf('task_A: coverage step failed; the briefs\' coverage could not be found, so they keep their symbols and their call sites are worked out from the code') >= 0, true)
    eq('planner line', (planLineOf().coverage || {}).notFound, 'the coverage step failed: failed: task_A coverage')
    eq('symbols kept', symbolsOf('B1'), ['Foo (remove)'])
    eq('derive told', (PROMPTS['task_A B1 derive'] || '').indexOf('Its coverage could not be found') >= 0, true)
    eq('derived', derivedOf('task_A B1'), 'c.go')
  },
  'a brief whose coverage command fails keeps its symbols, and the log and its plan\'s line say why': async function () {
    CONTRACTOF.task_A = 'plan_a'
    var why = 'mason: file: ./f1 isn\'t in clean form; write f1'
    COVUNKNOWN.task_A = [{ id: 'B1', why: why }]
    PLANS.task_A = [brief('B0', 0, ['f0']), symBrief('B1', 1, [['Foo', 'remove']], ['./f1'])]
    DERIVED['task_A B1'] = { callSites: ['c.go'], goldenFiles: [] }
    await runOnce()
    eq('log', LOG.indexOf('task_A: brief B1: its coverage could not be found (' + why + '); it keeps its symbols and its call sites are worked out from the code') >= 0, true)
    eq('planner line', (planLineOf().coverage || {}).unknown, [{ id: 'B1', why: why }])
    eq('derive told', (PROMPTS['task_A B1 derive'] || '').indexOf('Its coverage could not be found (mason: file: ./f1') >= 0, true)
    eq('derived', derivedOf('task_A B1'), 'c.go')
  },
  'an uncovered fix brief that removes a symbol keeps its symbols and gets its call sites': async function () {
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [brief('B0', 0, ['f0'])]
    CHOICES['task_A review 1 findings'] = ['f-one']
    FIXPLANS['task_A fix plan 1'] = [symBrief('F1', 1, [['Foo', 'remove']], ['fx1'])]
    UNCOVERED.task_A = ['F1']
    DERIVED['task_A F1'] = { callSites: ['c.go'], goldenFiles: [] }
    await runOnce()
    eq('symbols kept', symbolsOf('F1', 1), ['Foo (remove)'])
    eq('derived', derivedOf('task_A fix 1 F1'), 'c.go')
  },
  'a re-cut that removes a symbol the first cut didn\'t gets that symbol\'s call sites': async function () {
    recutCase([], [['Foo', 'remove']])
    DERIVED['task_A B1 recut'] = { callSites: ['c.go'], goldenFiles: [] }
    await runOnce()
    eq('derive ran', has('task_A B1 recut derive'), true)
    eq('from the code', (PROMPTS['task_A B1 recut derive'] || '').indexOf('from the code itself') >= 0, true)
    eq('symbol bounds', (PROMPTS['task_A B1 recut implement'] || '').indexOf('Bounds: the symbols you may touch') >= 0, true)
    eq('derived', derivedOf('task_A B1 recut implement'), 'c.go')
    eq('line symbols', symbolsOf('B1'), ['Foo (remove)'])
  },
  'a re-cut that keeps the first cut\'s removed symbol derives nothing again': async function () {
    recutCase([['Foo', 'remove']], [['Foo', 'remove']])
    DERIVED['task_A B1'] = { callSites: ['c.go'], goldenFiles: [] }
    await runOnce()
    eq('no derive call', has('task_A B1 recut derive'), false)
    eq('first call sites kept', derivedOf('task_A B1 recut implement'), 'c.go')
  },
  'a failed re-cut derive keeps the first cut\'s call sites and still builds the re-cut': async function () {
    recutCase([['Bar', 'remove']], [['Foo', 'remove']])
    DERIVED['task_A B1'] = { callSites: ['b.go'], goldenFiles: [] }
    FAIL['task_A B1 recut derive'] = true
    await runOnce()
    eq('log', LOG.indexOf('task_A: brief B1 re-cut derive step failed; it keeps the first cut\'s call sites') >= 0, true)
    eq('derived', derivedOf('task_A B1 recut implement'), 'b.go')
    eq('gatePassed', outOf('B1').gatePassed, true)
  },
  'a re-cut of a task with no change contract derives nothing': async function () {
    recutCase([], [['Foo', 'remove']])
    delete CONTRACTOF.task_A
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    await runOnce()
    eq('re-cut built', has('task_A B1 recut implement'), true)
    eq('no derive call', has('task_A B1 recut derive'), false)
    eq('files only', PROMPTS['task_A B1 recut implement'].indexOf('Bounds (files only): the files you may change: f1') >= 0, true)
    eq('line bounds', lineOf('B1').bounds, { symbols: [], helperFiles: [], packages: [], files: ['f1'] })
  },
  'every implementer prompt holds one test command, the contract-wrong exit and the brief line': async function () {
    await runOnce()
    ;['task_A B1', 'task_A B2'].forEach(function (L) {
      var p = PROMPTS[L]
      eq(L + ' one test line', p.split('\n').filter(function (l) { return l.indexOf('Test command') === 0 }).length, 1)
      eq(L + ' contract wrong', p.indexOf("Contract wrong: if the change contract doesn't fit the code, stop. Don't work around it. Commit what passes and return contractWrong true, with what in the change contract doesn't fit in contractWrongWhy.") >= 0, true)
      eq(L + ' brief line', p.indexOf('end every commit message with the line Brief: ' + L.split(' ')[1] + ', before the trailer lines.') >= 0, true)
    })
    eq('departures', PROMPTS['task_A B1'].indexOf("listed in your report's departures") >= 0, true)
  },
  'a brief returning contractWrong that the planner can\'t re-cut is not passed and the task blocks as contract broken': async function () {
    CWRONG['task_A B1'] = 'the signature differs'
    MISFIT['task_A B1 misfit recut'] = { ok: true, problem: '', action: 'revise', reason: 'no cut' }
    var r = await runOnce()
    var a = r.blocked.find(function (b) { return b.task === 'task_A' })
    eq('reason', a && a.reason, "task_A: contract broken: brief B1 reported 'contract wrong' (the signature differs); the planner says the change contract needs revising: no cut")
    eq('actions', FS[tf('task_A', 1) + '/contract-wrong/output.json'].actions, ['revise'])
    var out = FS[tf('task_A', 1) + '/waves/briefs/B1/output.json']
    eq('gate', out.gatePassed, false)
    eq('problem', out.problem, 'contract wrong: the planner says the change contract needs revising: no cut')
    eq('no restart', has('task_A B1 restart'), false)
    eq('later brief not built', has('task_A B2'), false)
  },
  'a brief that removes or changes a signature gets its derived call sites and golden files, and its bounds stay as planned': async function () {
    CONTRACTOF.task_A = 'plan_a'
    var bounds = { symbols: [{ name: 'Foo', op: 'remove' }, { name: 'Bar', op: 'change signature' }], helperFiles: [], packages: [], files: ['x/a.go'] }
    PLANS.task_A = [
      { id: 'B1', wave: 0, title: 't', brief: 'do 1', model: 'sonnet', test: 't', bounds: bounds },
      { id: 'B2', wave: 2, title: 't', brief: 'do 2', model: 'sonnet', test: 't', bounds: { symbols: [{ name: 'Baz', op: 'add' }], helperFiles: [], packages: [], files: ['x/b.go'] } },
    ]
    DERIVED['task_A B1'] = { callSites: ['c.go'], goldenFiles: ['testdata/c.golden'] }
    await runOnce()
    var p = PROMPTS['task_A B1']
    eq('derive prompt names symbols', PROMPTS['task_A B1 derive'].indexOf('- Foo (remove)\n- Bar (change signature)') >= 0, true)
    eq('call site', p.indexOf('Derived from your bounds (call sites and golden files your changes reach; you may change them too): c.go, testdata/c.golden') >= 0, true)
    eq('bounds unchanged', FS[tf('task_A', 1) + '/plan/output.json'].briefs[0].bounds, bounds)
    eq('add only: no derive call', has('task_A B2 derive'), false)
    eq('add only: no derived line', PROMPTS['task_A B2'].indexOf('Derived from your bounds') < 0, true)
  },
  'a failed derive step fails the plan stage': async function () {
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [{ id: 'B1', wave: 0, title: 't', brief: 'do 1', model: 'sonnet', test: 't', bounds: { symbols: [{ name: 'Foo', op: 'remove' }], helperFiles: [], packages: [], files: ['f1'] } }]
    FAIL['task_A B1 derive'] = true
    var r = await runOnce()
    eq('finished', r.finished, false)
    eq('no brief built', has('task_A B1'), false)
  },
  'a test command that selects the slow tag fails the plan, and the run replans on a re-run': async function () {
    var cmds = ['make test-slow', 'go test -tags slow ./x', 'GOFLAGS=-tags=slow go test ./...', "go test -tags 'integration slow' ./...", 'go test -tags="integration,slow" ./x', 'make test TAGS=slow']
    for (var i = 0; i < cmds.length; i++) {
      reset()
      PLANS.task_A = [{ id: 'B1', wave: 1, title: 't', brief: 'do 1', model: 'sonnet', test: cmds[i], bounds: { symbols: [], helperFiles: [], packages: [], files: ['f1'] } }]
      var r = await runOnce()
      eq(cmds[i] + ' finished', r.finished, false)
      eq(cmds[i] + ' no brief built', has('task_A B1'), false)
      eq(cmds[i] + ' problem', FS[tf('task_A', 1) + '/plan/output.json'].problem, 'brief B1: the test command selects the slow tag: ' + cmds[i])
      PLANS.task_A = [brief('B1', 1, ['f1'])]
      await runOnce()
      eq(cmds[i] + ' replanned and built', has('task_A B1'), true)
    }
  },
  'go vet with the slow tag only compiles the slow tests, so it is a fast test command': async function () {
    PLANS.task_A = [Object.assign(brief('B1', 1, ['f1']), { test: 'gofmt -l x && go vet -tags slow ./x' })]
    await runOnce()
    eq('built', has('task_A B1'), true)
    reset()
    PLANS.task_A = [Object.assign(brief('B1', 1, ['f1']), { test: 'go vet -tags slow ./x && go test -tags slow ./x' })]
    await runOnce()
    eq('a slow test run after it is refused', has('task_A B1'), false)
  },
  'a tag that only contains slow is not the slow tag': async function () {
    PLANS.task_A = [{ id: 'B1', wave: 1, title: 't', brief: 'do 1', model: 'sonnet', test: 'go test -tags=slow-ish ./x', bounds: { symbols: [], helperFiles: [], packages: [], files: ['f1'] } }]
    await runOnce()
    eq('built', has('task_A B1'), true)
  },
  'a brief with no test command fails the plan': async function () {
    PLANS.task_A = [{ id: 'B1', wave: 1, title: 't', brief: 'do 1', model: 'sonnet', test: '', bounds: { symbols: [], helperFiles: [], packages: [], files: ['f1'] } }]
    var r = await runOnce()
    eq('finished', r.finished, false)
    eq('problem', FS[tf('task_A', 1) + '/plan/output.json'].problem, 'brief B1: no test command')
  },
  'two wave 1 briefs whose derived call sites share a file go to different waves': async function () {
    CONTRACTOF.task_A = 'plan_a'
    var rm = function (f) { return { symbols: [{ name: 'S' + f, op: 'remove' }], helperFiles: [], packages: [], files: [f] } }
    PLANS.task_A = [brief('B0', 0, ['f0']), { id: 'B1', wave: 1, title: 't', brief: 'do 1', model: 'sonnet', test: 't', bounds: rm('f1') }, { id: 'B2', wave: 1, title: 't', brief: 'do 2', model: 'sonnet', test: 't', bounds: rm('f2') }]
    DERIVED['task_A B1'] = { callSites: ['c.go'], goldenFiles: [] }
    DERIVED['task_A B2'] = { callSites: ['c.go'], goldenFiles: [] }
    await runOnce()
    var ws = FS[tf('task_A', 1) + '/plan/output.json'].briefs.map(function (b) { return b.id + ':' + b.wave })
    eq('waves', ws, ['B0:0', 'B1:1', 'B2:2'])
  },
  'a commit with no Brief line that touches only a derived call site goes to that brief, as a stray': async function () {
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [brief('B0', 0, ['f0']), { id: 'B1', wave: 1, title: 't', brief: 'do 1', model: 'sonnet', test: 't', bounds: { symbols: [{ name: 'S', op: 'remove' }], helperFiles: [], packages: [], files: ['f1'] } }]
    DERIVED['task_A B1'] = { callSites: ['c.go'], goldenFiles: [] }
    BRIEFLINE['task_A B1'] = ''
    FILES['task_A B1'] = ['c.go']
    await runOnce()
    var out = FS[tf('task_A', 1) + '/waves/briefs/B1/output.json']
    eq('noBriefLine', out.drift.noBriefLine, ['c2'])
    eq('gate', out.gatePassed, true)
  },
  'a change to a file outside its bounds passes the gate and is listed on the brief\'s line': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2'])]
    FILES['task_A B1'] = ['f1', 'h1']
    var r = await runOnce()
    eq('gate', outOf('B1').gatePassed, true)
    eq('no restart', has('task_A B1 restart'), false)
    eq('finished', r.finished, true)
    eq('files', driftOf('B1').files, ['h1'])
    eq('othersFiles', driftOf('B1').othersFiles, [])
  },
  'a change to a file another brief of the wave owns passes the gate and is listed on the brief\'s line': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2'])]
    FILES['task_A B2'] = ['f1', 'f2']
    var r = await runOnce()
    eq('gate', outOf('B2').gatePassed, true)
    eq('no restart', has('task_A B2 restart'), false)
    eq('no re-cut', has('task_A B2 recut'), false)
    eq('no block', r.blocked, [])
    eq('files', driftOf('B2').files, ['f1'])
    eq('othersFiles', driftOf('B2').othersFiles, [{ file: 'f1', brief: 'B1' }])
  },
  'an exported symbol the bounds don\'t name, added, removed or re-signed, passes the gate and is listed on the brief\'s line': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    GATE['task_A B1 gate api'] = apiChanged([{ name: 'example.com/p.Add', file: 'f1', how: 'added' }, { name: 'example.com/p.Rem', file: 'f1', how: 'removed' }, { name: 'example.com/p.Sig', file: 'f1', how: 'signature' }, { name: 'example.com/p.Other', file: 'zz', how: 'added' }])
    await runOnce()
    eq('gate', outOf('B1').gatePassed, true)
    eq('no restart', has('task_A B1 restart'), false)
    eq('symbols', driftOf('B1').symbols, [{ name: 'example.com/p.Add', file: 'f1', how: 'added', op: '' }, { name: 'example.com/p.Rem', file: 'f1', how: 'removed', op: '' }, { name: 'example.com/p.Sig', file: 'f1', how: 'signature', op: '' }])
    reset()
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [brief('B0', 0, ['f0']), { id: 'B1', wave: 1, title: 't', brief: 'do 1', model: 'sonnet', test: 't', bounds: { symbols: [], helperFiles: [], packages: ['p/old'], files: ['f1'] } }]
    FILES['task_A B1'] = ['f1', 'p/old/foo.go']
    GATE['task_A B1 gate api'] = apiChanged([{ name: 'example.com/p/old.Gone', file: 'p/old/foo.go', how: 'removed' }])
    await runOnce()
    eq('package gate', outOf('B1').gatePassed, true)
    eq('package symbols', driftOf('B1').symbols, [])
  },
  'a package move whose bounds name both folders lists neither end as drift': async function () {
    var setup = function (packages) {
      CONTRACTOF.task_A = 'plan_a'
      PLANS.task_A = [brief('B0', 0, ['f0']), { id: 'B1', wave: 1, title: 't', brief: 'do 1', model: 'sonnet', test: 't', bounds: { symbols: [], helperFiles: [], packages: packages, files: ['f1'] } }]
      FILES['task_A B1'] = ['f1', 'p/old/foo.go', 'p/new/foo.go']
      GATE['task_A B1 gate api'] = apiChanged([{ name: 'example.com/p/old.Gone', file: 'p/old/foo.go', how: 'removed' }, { name: 'example.com/p/new.Gone', file: 'p/new/foo.go', how: 'added' }])
    }
    setup(['p/old', 'p/new'])
    await runOnce()
    eq('gate', outOf('B1').gatePassed, true)
    eq('symbols', driftOf('B1').symbols, [])
    reset()
    setup(['p/old'])
    await runOnce()
    eq('unnamed destination', driftOf('B1').symbols, [{ name: 'example.com/p/new.Gone', file: 'p/new/foo.go', how: 'added', op: '' }])
  },
  'a named symbol changed beyond its operation passes the gate and is listed on the brief\'s line': async function () {
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [brief('B0', 0, ['f0']), { id: 'B1', wave: 1, title: 't', brief: 'do 1', model: 'sonnet', test: 't', bounds: { symbols: [{ name: 'p.Foo', op: 'change body' }, { name: 'p.Bar', op: 'change signature' }], helperFiles: [], packages: [], files: ['f1'] } }]
    GATE['task_A B1 gate api'] = apiChanged([{ name: 'example.com/p.Foo', file: 'f1', how: 'signature' }, { name: 'example.com/p.Bar', file: 'f1', how: 'signature' }])
    await runOnce()
    eq('gate', outOf('B1').gatePassed, true)
    eq('symbols', driftOf('B1').symbols, [{ name: 'example.com/p.Foo', file: 'f1', how: 'signature', op: 'change body' }])
    eq('api prompt', (PROMPTS['task_A B1 gate api'] || '').indexOf("'signature' for one it lists as changed in its signature ('signature' or 'signature and source')") >= 0, true)
  },
  'a commit with no Brief line passes its brief\'s gate and is listed on its line': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2'])]
    BRIEFLINE['task_A B2'] = ''
    var r = await runOnce()
    eq('gate', outOf('B2').gatePassed, true)
    eq('no restart', has('task_A B2 restart'), false)
    eq('no block', r.blocked, [])
    eq('noBriefLine', driftOf('B2').noBriefLine, ['c' + GIT.indexOf('task_A B2')])
  },
  'a commit with no Brief line and no single owner is listed on the lines of the briefs owning its files': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2'])]
    BRIEFLINE['task_A B2'] = ''
    FILES['task_A B2'] = ['f1', 'f2']
    await runOnce()
    var h = 'c' + GIT.indexOf('task_A B2')
    ;['B1', 'B2'].forEach(function (id) {
      eq(id + ' noBriefLine', driftOf(id).noBriefLine, [h])
      eq(id + ' not in commits', (outOf(id).commits || []).indexOf(h), -1)
    })
  },
  'a fixer\'s change to an exported signature the bounds don\'t name passes the gate and is listed on the brief\'s line': async function () {
    TOOLS.task_A = FIX
    PLANS.task_A = [brief('B1', 1, ['p/a'])]
    FIXED['task_A B1 gate fixers'] = ['p/b']
    GATE['task_A B1 gate api'] = apiChanged([{ name: 'example.com/p.Pub', file: 'p/b', how: 'signature' }])
    await runOnce()
    eq('gate', outOf('B1').gatePassed, true)
    eq('no restart', has('task_A B1 restart'), false)
    eq('symbols', driftOf('B1').symbols, [{ name: 'example.com/p.Pub', file: 'p/b', how: 'signature', op: '' }])
  },
  'a brief with a change to another brief\'s file whose build fails takes its restart, not a block': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2'])]
    FILES['task_A B2'] = ['f1', 'f2']
    BRIEFLINE['task_A B2 restart'] = 'B2'
    FILES['task_A B2 restart'] = ['f2']
    GATE['task_A B2 gate build'] = [gateFails('build broke in f2'), apiChanged([])]
    var r = await runOnce()
    eq('restart', has('task_A B2 restart'), true)
    eq('no block', r.blocked, [])
    var lines = runLog('brief').filter(function (l) { return l.task === 'task_A' && l.id === 'B2' })
    eq('has lines', lines.length > 0, true)
    lines.forEach(function (l) { eq('othersFiles', (l.drift || {}).othersFiles, [{ file: 'f1', brief: 'B1' }]) })
  },
  'a brief with a commit with no Brief line whose tests fail after its restart goes to the planner\'s re-cut, not a block': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2'])]
    BRIEFLINE['task_A B2'] = ''
    BRIEFLINE['task_A B2 restart'] = 'B2'
    FILES['task_A B2 restart'] = ['f2']
    GATE['task_A B2 gate test'] = [gateFails('TestTwo fails in f2'), gateFails('TestTwo fails in f2')]
    var r = await runOnce()
    eq('re-cut', has('task_A B2 recut'), true)
    eq('restart before re-cut', CALLS.indexOf('task_A B2 restart') >= 0 && CALLS.indexOf('task_A B2 restart') < CALLS.indexOf('task_A B2 recut'), true)
    eq('noBriefLine', driftOf('B2').noBriefLine, ['c' + GIT.indexOf('task_A B2')])
  },
  'a symbol comparison that can\'t run passes the gate, and the brief\'s line and the reviewer\'s prompt say why': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    GATE['task_A B1 gate api'] = gateFails('symbols command failed')
    await runOnce()
    eq('gate', outOf('B1').gatePassed, true)
    eq('no restart', has('task_A B1 restart'), false)
    eq('line', String(driftOf('B1').symbolsNotChecked).indexOf('symbols command failed') >= 0, true)
    var row = rowOf('task_A review 1', 'B1')
    eq('reviewer prompt', row.indexOf('symbols not checked: ') >= 0 && row.indexOf('symbols command failed') >= 0, true)
  },
  'a brief whose toolset has no symbol comparison passes its gate and its line says its symbols weren\'t checked': async function () {
    TOOLS.task_A = DEFAULT_TOOLS.filter(function (t) { return t.name !== 'api' })
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    await runOnce()
    eq('gate', outOf('B1').gatePassed, true)
    eq('line', driftOf('B1').symbolsNotChecked, 'no toolset gives its files a symbol comparison')
    reset()
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    GATE['task_A B1 gate api'] = { ok: true, problem: '', passed: false, failures: [], changed: [] }
    await runOnce()
    eq('unnamed failure gate', outOf('B1').gatePassed, true)
    eq('unnamed failure line', driftOf('B1').symbolsNotChecked, 'the symbol comparison failed and named no failure')
  },
  'the reviewer is given each brief\'s drift, fix briefs\' included, beside its commits': async function () {
    FILES['task_A B1'] = ['f1', 'h1']
    CHOICES['task_A review 1 findings'] = ['f-one']
    FILES['task_A fix 1 F1'] = ['fx1', 'h2']
    await runOnce()
    var has3 = function (row, a, b, c) { return row.indexOf(a) >= 0 && row.indexOf(b) >= 0 && row.indexOf(c) >= 0 }
    eq('B1 row', has3(rowOf('task_A review 2', 'B1'), '(waves; ', 'commits c' + GIT.indexOf('task_A B1'), 'h1'), true)
    eq('F1 row', has3(rowOf('task_A review 2', 'F1'), '(fix round 1; ', 'commits c' + GIT.indexOf('task_A fix 1 F1'), 'h2'), true)
    eq('no drift', rowOf('task_A review 2', 'B2').indexOf('no drift') >= 0, true)
    eq('not left to the brief writer', (PROMPTS['task_A review brief 2'] || '').indexOf('- brief B1 ('), -1)
  },
  'a run stopped before the review gives the reviewer the drift of briefs gated in an earlier pass': async function () {
    var setup = function () {
      PLANS.task_A = [brief('B1', 1, ['f1'])]
      FILES['task_A B1'] = ['f1', 'h1']
    }
    setup()
    await stoppedAt('task_A review brief 1')
    await runOnce()
    var read = CALLS.indexOf('read run log')
    eq('log read before the review brief', read >= 0 && read < CALLS.indexOf('task_A review brief 1'), true)
    eq('not built again', has('task_A B1'), false)
    eq('row', rowOf('task_A review 1', 'B1').indexOf('h1') >= 0, true)
    reset()
    setup()
    await stoppedAt('task_A review brief 1')
    FAIL['read run log'] = true
    await runOnce()
    eq('partial', (PROMPTS['task_A review 1'] || '').indexOf("- the run log couldn't be read back") >= 0, true)
  },
  'fixers run on the gate checkout before the first gate step': async function () {
    TOOLS.task_A = FIX
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    FIXED['task_A B1 gate fixers'] = ['f1']
    await runOnce()
    var i = function (c) { return CALLS.indexOf(c) }
    eq('order', i('task_A B1 gate checkout') < i('task_A B1 gate fixers') && i('task_A B1 gate fixers') < i('task_A B1 gate fixer commit') && i('task_A B1 gate fixer commit') < i('task_A B1 gate format'), true)
    var p = PROMPTS['task_A B1 gate fixers']
    eq('fixer command', p.indexOf('run-tidy') >= 0, true)
    eq('checkout', p.indexOf('/ws/.worktrees/R-gate-task_A-B1') >= 0, true)
    eq('gate', FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'].gatePassed, true)
  },
  'only the brief\'s own and generated files are committed from a fixer': async function () {
    TOOLS.task_A = FIX
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2'])]
    FIXED['task_A B1 gate fixers'] = ['f1', 'f1.gen', 'f2', 'old/unrelated.go']
    await runOnce()
    var p = PROMPTS['task_A B1 gate fixer commit']
    eq('commit', p.indexOf('Commit these files: f1 f1.gen') >= 0, true)
    eq('discard', p.indexOf('Discard these: f2 old/unrelated.go') >= 0, true)
    eq('brief line', p.indexOf('Brief: B1') >= 0, true)
    var out = FS[tf('task_A', 1) + '/waves/briefs/B1/output.json']
    eq('kept', out.fixerKept, ['f1', 'f1.gen'])
    eq('dropped', out.fixerDropped, ['f2', 'old/unrelated.go'])
  },
  'a fixer\'s change is not a stray': async function () {
    TOOLS.task_A = FIX
    PLANS.task_A = [brief('B1', 1, ['p/a'])]
    FIXED['task_A B1 gate fixers'] = ['p/b']
    await runOnce()
    var out = FS[tf('task_A', 1) + '/waves/briefs/B1/output.json']
    eq('gate', out.gatePassed, true)
    eq('files', out.drift.files, [])
    eq('no stray log', LOG.filter(function (l) { return l.indexOf('stray') >= 0 }).length, 0)
  },
  'an empty cherry-pick of a fixer commit is nothing to commit, and the gate carries on': async function () {
    TOOLS.task_A = FIX
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    FIXED['task_A B1 gate fixers'] = ['f1']
    EMPTYPICK['task_A B1 gate fixer commit'] = true
    await runOnce()
    eq('skip', PROMPTS['task_A B1 gate fixer commit'].indexOf('git cherry-pick --skip') >= 0, true)
    var out = FS[tf('task_A', 1) + '/waves/briefs/B1/output.json']
    eq('gate', out.gatePassed, true)
    eq('test ran', has('task_A B1 gate test'), true)
  },
  'a failure naming only an untouched test file in the brief\'s package is counted against the brief': async function () {
    PLANS.task_A = [brief('B1', 1, ['p/a.go']), brief('B2', 1, ['q/b.go'])]
    GATE['task_A B1 gate test'] = { ok: true, problem: '', passed: false, failures: [{ files: ['p/a_test.go'], text: 'TestA fails in p/a_test.go' }] }
    await runOnce()
    var o = FS[tf('task_A', 1) + '/waves/briefs/B1/output.json']
    eq('gatePassed', o.gatePassed, false)
    eq('problem', o.problem.indexOf('TestA fails') >= 0, true)
    eq('no regate', has('task_A B1 regate checkout'), false)
  },
  'a brief owed a regate is saved as not passed until the regate is done': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2'])]
    GATE['task_A B1 gate test'] = { ok: true, problem: '', passed: false, failures: [{ files: ['f2'], text: 'TestTwo fails in f2' }] }
    var snap
    HOOKS['task_A B1 regate checkout'] = function () { snap = JSON.parse(JSON.stringify(FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'])) }
    await runOnce()
    eq('pending', [snap.gatePassed, snap.regatePending, snap.implemented], [false, true, true])
    eq('done', FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'].gatePassed, true)
  },
  'a gate checkout a stopped run left behind is cleared before the checkout is made': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    await runOnce()
    var c = PROMPTS['task_A B1 gate checkout']
    eq('clear', c.indexOf('worktree remove --force /ws/.worktrees/R-gate-task_A-B1 ') >= 0 && c.indexOf('rm -rf /ws/.worktrees/R-gate-task_A-B1') >= 0, true)
    eq('before add', c.indexOf('rm -rf') < c.indexOf('worktree add'), true)
    eq('api start', PROMPTS['task_A B1 gate api'].indexOf('worktree remove --force /ws/.worktrees/R-gate-task_A-B1-start ') >= 0, true)
  },
  'a bounds symbol names an exported symbol by package and name, not by name alone': async function () {
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [brief('B0', 0, ['f0']), { id: 'B1', wave: 1, title: 't', brief: 'do 1', model: 'sonnet', test: 't', bounds: { symbols: [{ name: 'p.Foo', op: 'add' }], helperFiles: [], packages: [], files: ['f1'] } }]
    GATE['task_A B1 gate api'] = { ok: true, problem: '', passed: true, failures: [], changed: [{ name: 'example.com/zp.Foo', file: 'f1', how: 'added' }, { name: 'example.com/p.T.Foo', file: 'f1', how: 'added' }] }
    await runOnce()
    var o = FS[tf('task_A', 1) + '/waves/briefs/B1/output.json']
    eq('gatePassed', o.gatePassed, true)
    eq('symbols', driftOf('B1').symbols, [{ name: 'example.com/zp.Foo', file: 'f1', how: 'added', op: '' }, { name: 'example.com/p.T.Foo', file: 'f1', how: 'added', op: '' }])
  },
  'a regate runs no fixers': async function () {
    TOOLS.task_A = FIX
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2'])]
    GATE['task_A B1 gate test'] = { ok: true, problem: '', passed: false, failures: [{ files: ['f2'], text: 'TestTwo fails' }] }
    await runOnce()
    eq('regate checkout', has('task_A B1 regate checkout'), true)
    eq('regate fixers', has('task_A B1 regate fixers'), false)
  },
  'a regate keeps the first gate\'s drift and runs no symbol comparison': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2'])]
    FILES['task_A B1'] = ['f1', 'h1']
    GATE['task_A B1 gate api'] = apiChanged([{ name: 'example.com/p.Pub', file: 'f1', how: 'added' }])
    GATE['task_A B1 gate test'] = { ok: true, problem: '', passed: false, failures: [{ files: ['f2'], text: 'TestTwo fails in f2' }] }
    await runOnce()
    eq('regate ran', has('task_A B1 regate checkout'), true)
    eq('no api on regate', has('task_A B1 regate api'), false)
    eq('gate', outOf('B1').gatePassed, true)
    eq('files', driftOf('B1').files, ['h1'])
    eq('symbols', driftOf('B1').symbols, [{ name: 'example.com/p.Pub', file: 'f1', how: 'added', op: '' }])
  },
  'a wave 0 that builds but runs no tests fails with its own message': async function () {
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [brief('B0', 0, ['f0'])]
    WAVE0.task_A = { ok: true, problem: '', builds: true, ran: 0, passed: [] }
    await runOnce()
    eq('problem', FS[tf('task_A', 1) + '/waves/briefs/B0/output.json'].problem, "wave 0's test command ran no tests")
    WAVE0.task_A = { ok: true, problem: '', builds: false, ran: 0, passed: [] }
    reset()
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [brief('B0', 0, ['f0'])]
    WAVE0.task_A = { ok: true, problem: '', builds: false, ran: 0, passed: [] }
    await runOnce()
    eq('problem builds', FS[tf('task_A', 1) + '/waves/briefs/B0/output.json'].problem, "wave 0's tests don't build")
  },
  'an implementer prompt says to commit only its own files, how the test run and a foreign failure are handled': async function () {
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [brief('B0', 0, ['f0']), brief('B1', 1, ['f1'])]
    await runOnce()
    eq('only', PROMPTS['task_A B1'].indexOf('git commit --only -- <your files>') >= 0, true)
    eq('lock', PROMPTS['task_A B1'].indexOf('Retry when the index is locked') >= 0, true)
    eq('foreign', PROMPTS['task_A B1'].indexOf('names only files outside your bounds is not yours to fix') >= 0, true)
    eq('wave 0 fails', PROMPTS['task_A B0'].indexOf('commit your tests even though they fail') >= 0, true)
    eq('wave 1 not', PROMPTS['task_A B1'].indexOf('even though they fail') < 0, true)
  },
  'a re-run after the commits step failed builds no brief again and reads the commits from the saved start': async function () {
    FAIL['task_A wave 1 commits'] = true
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2'])]
    var r = await runOnce()
    eq('unfinished', r.finished, false)
    eq('git after run 1', GIT, ['base', 'task_A B1', 'task_A B2', 'task_B B1', 'task_B B2', 'task_C B1', 'task_C B2'])
    delete FAIL['task_A wave 1 commits']
    r = await runOnce()
    eq('git after run 2', GIT.filter(function (c) { return / B\d$/.test(c) && c.indexOf('task_A') === 0 }), ['task_A B1', 'task_A B2'])
    eq('B1 gate', FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'].gatePassed, true)
  },
  'a brief with make test passes its gate': async function () {
    PLANS.task_A = [{ id: 'B1', wave: 1, title: 't', brief: 'do 1', model: 'sonnet', test: 'make test', bounds: { symbols: [], helperFiles: [], packages: [], files: ['f1'] } }]
    await runOnce()
    var out = FS[tf('task_A', 1) + '/waves/briefs/B1/output.json']
    eq('gate', out.gatePassed, true)
    eq('no slowTag', out.slowTag, undefined)
  },
  'a contract task builds its wave 0 brief first, on sonnet': async function () {
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B0', 0, ['f0'])]
    await runOnce()
    eq('first implementer', CALLS.filter(function (c) { return / B\d$/.test(c) })[0], 'task_A B0')
    eq('wave 0 model', OPTS['task_A B0'].model, 'sonnet')
    eq('B1 built', has('task_A B1'), true)
  },
  'a contract task whose plan has no wave 0 fails its plan': async function () {
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    var r = await runOnce()
    eq('finished', r.finished, false)
    eq('problem', FS[tf('task_A', 1) + '/plan/output.json'].problem, 'the task has a change contract but no single wave 0 brief')
    eq('nothing built', has('task_A B1'), false)
  },
  'a task with no change contract runs no wave 0 brief': async function () {
    PLANS.task_A = [brief('B0', 0, ['f0']), brief('B1', 1, ['f1'])]
    var r = await runOnce()
    eq('finished', r.finished, false)
    eq('problem', FS[tf('task_A', 1) + '/plan/output.json'].problem, 'a task with no change contract has no wave 0; the plan gave B0 wave 0')
    eq('no wave 0 brief', has('task_A B0'), false)
  },
  'two briefs of a wave that change the same file go to different waves': async function () {
    PLANS.task_A = [brief('B1', 1, ['x']), brief('B2', 1, ['x']), brief('B3', 2, ['y'])]
    await runOnce()
    eq('waves', FS[tf('task_A', 1) + '/plan/output.json'].briefs.map(function (b) { return b.id + ':' + b.wave }), ['B1:1', 'B2:2', 'B3:3'])
  },
  'the briefs of a wave run at the same time in the run worktree and branch': async function () {
    PLANS.task_A = [brief('B1', 1, ['a']), brief('B2', 1, ['b']), brief('B3', 1, ['c'])]
    await runOnce()
    eq('max in flight', MAXINFLIGHT, 3)
    ;['B1', 'B2', 'B3'].forEach(function (b) {
      var p = PROMPTS['task_A ' + b]
      eq(b + ' worktree and branch', p.indexOf('in ' + ARGS.worktree + ', on branch ' + ARGS.branch) >= 0, true)
    })
  },
  'a failed brief stops only its task, the later task finishes, and the re-run resumes on it': async function () {
    FAIL['task_B wave 2 commits'] = true
    await runOnce()
    eq('run 1 git', GIT, A1.concat(['task_B B1', 'task_B B2', 'task_C B1', 'task_C B2']))
    eq('task_C finished', endedOf('task_C'), 'finished')
    delete FAIL['task_B wave 2 commits']
    var r = await runOnce()
    eq('run 2 finished', r.finished, true)
    eq('brief whose gate passed not built again', has('task_B B1'), false)
    eq('brief implemented not built again', has('task_B B2'), false)
    var p = PROMPTS['task_B wave 2 commits'] || ''
    eq('ranges', p.indexOf('Ranges: c2..c4 c6..HEAD') >= 0, true)
    eq('wave start', p.indexOf('^c3') >= 0, true)
    eq('listed commits', (FS[tf('task_B', 2) + '/waves/briefs/B2/output.json'] || {}).commits, ['c4'])
    eq('review covers only task_B', REVIEWED['task_B review 1'], ['task_B B1', 'task_B B2'])
  },
  'a failed review stops only its task, and the re-run reviews only that task\'s own commits': async function () {
    FAIL['task_A review 1'] = true
    await runOnce()
    eq('run 1 git', GIT, A1.concat(['task_B B1', 'task_B B2', 'task_C B1', 'task_C B2']))
    delete FAIL['task_A review 1']
    await runOnce()
    eq('change', reviewChange(1), 'c0..c2 c6..HEAD')
    eq('review covers only task_A', REVIEWED['task_A review 1'], ['task_A B1', 'task_A B2'])
    eq('plan reused', has('task_A plan'), false)
    eq('waves not run again', has('task_A B1'), false)
  },
  'a task whose review rounds stop without a block lets a later task that doesn\'t depend on it finish in the same pass': async function () {
    CHOICES['task_A review 1 findings'] = ['f-one']
    FIXPLANS['task_A fix plan 1'] = []
    var r = await runOnce()
    eq('task_A', endedOf('task_A'), 'stopped: rounds')
    eq('task_B', endedOf('task_B'), 'finished')
    eq('task_C', endedOf('task_C'), 'finished')
    eq('task_C built', has('task_C B1'), true)
    eq('no block', r.blocked, [])
    eq('unfinished', r.finished, false)
  },
  'a pass goes on past a stopped task in build order': async function () {
    FAIL['task_A plan'] = true
    await runOnce()
    var clean = CALLS.indexOf('task_A stop clean'), b = CALLS.indexOf('task_B plan'), c = CALLS.indexOf('task_C plan')
    eq('clean, then task_B, then task_C', clean >= 0 && clean < b && b < c, true)
    eq('task lines', latestLog('task').map(function (l) { return [l.task, l.ended] }), [['task_A', 'stopped: plan'], ['task_B', 'finished'], ['task_C', 'finished']])
  },
  'a stopped task holds back its dependents and theirs, and nothing else': async function () {
    OUTLINES = ['A', 'B', 'C', 'D']
    DEPS = { B: ['A'], C: ['B'] }
    FAIL['task_A plan'] = true
    var r = await runOnce()
    eq('task_B not built', has('task_B plan'), false)
    eq('task_C not built', has('task_C plan'), false)
    eq('task_D built', has('task_D B1'), true)
    eq('blocked', r.blocked.map(function (b) { return [b.reason, b.class, b.kind] }), [
      ['task_B is held back by task_A, which didn\'t finish in this pass', 'held back by a stopped task', 'dependent'],
      ['task_C is held back by task_B, which didn\'t finish in this pass', 'held back by a stopped task', 'dependent']])
    eq('task_B listed', part('Blocked tasks').indexOf('- task_B: task_B is held back by task_A') >= 0, true)
    eq('task_C listed', part('Blocked tasks').indexOf('- task_C: task_C is held back by task_B') >= 0, true)
    delete FAIL['task_A plan']
    await runOnce()
    eq('task_B built on the re-run', has('task_B plan'), true)
    eq('task_C built on the re-run', has('task_C plan'), true)
  },
  'a re-run takes up the stopped task and runs no stage of the finished tasks again': async function () {
    FAIL['task_A review 1'] = true
    await runOnce()
    eq('task_B finished', endedOf('task_B'), 'finished')
    eq('task_C finished', endedOf('task_C'), 'finished')
    delete FAIL['task_A review 1']
    LOG = []
    var r = await runOnce()
    eq('task_A taken up', has('task_A review 1'), true)
    eq('no call of the finished tasks', CALLS.filter(function (c) { return /^task_[BC] /.test(c) }), [])
    eq('task_B not built again', LOG.indexOf('task_B: finished; not built again') >= 0, true)
    eq('task_C not built again', LOG.indexOf('task_C: finished; not built again') >= 0, true)
    eq('finished', r.finished, true)
  },
  'a task taken up again after the host stopped its take-up is reviewed on its own commits': async function () {
    FAIL['task_A review 1'] = true
    await runOnce()
    delete FAIL['task_A review 1']
    await stoppedAt('task_A review 1')
    eq('spans', (FS[tf('task_A', 1) + '/spans/output.json'] || {}).spans, [{ from: 'c0', to: 'c2' }, { from: 'c6', to: '' }])
    await runOnce()
    eq('change', reviewChange(1), 'c0..c2 c6..HEAD')
    eq('reviewed', REVIEWED['task_A review 1'], ['task_A B1', 'task_A B2'])
  },
  'a task the host stopped after its take-up made commits is reviewed on them': async function () {
    FAIL['task_A review 1'] = true
    await runOnce()
    delete FAIL['task_A review 1']
    CHOICES['task_A review 1 findings'] = ['f-one']
    await stoppedAt('task_A review 2')
    eq('spans', (FS[tf('task_A', 1) + '/spans/output.json'] || {}).spans, [{ from: 'c0', to: 'c2' }, { from: 'c6', to: '' }])
    eq('fix committed last', [head(), GIT[GIT.length - 1]], ['c7', 'task_A fix 1 F1'])
    await runOnce()
    eq('change', reviewChange(2), 'c0..c2 c6..c7 c7..HEAD')
    eq('reviewed', REVIEWED['task_A review 2'], ['task_A B1', 'task_A B2', 'task_A fix 1 F1'])
  },
  'a brief restarted in a later pass is given only its own task\'s old diff': async function () {
    FAIL['task_B B2'] = true
    FAIL['task_B wave 2 commits'] = true
    await runOnce()
    eq('run 1 git', GIT, A1.concat(['task_B B1', 'task_C B1', 'task_C B2']))
    delete FAIL['task_B B2']
    delete FAIL['task_B wave 2 commits']
    await runOnce()
    eq('old diff', (PROMPTS['task_B B2 restart'] || '').indexOf('log -p <range> ^c3 -- f2, run for each of the ranges c2..c3 c5..HEAD in turn') >= 0, true)
  },
  'a stopped task\'s uncommitted changes are thrown away before the next task': async function () {
    HOOKS['task_A review 1'] = function () { DIRTY.push('half.go') }
    FAIL['task_A review 1'] = true
    await runOnce()
    var clean = CALLS.indexOf('task_A stop clean')
    eq('cleaned before task_B', clean >= 0 && clean < CALLS.indexOf('task_B plan'), true)
    ;[['task_B', 2], ['task_C', 3]].forEach(function (t) {
      ;[1, 2].forEach(function (w) {
        eq(t[0] + ' wave ' + w, filesIn(tf(t[0], t[1]) + '/waves/wave-' + w + '/output.json').indexOf('half.go'), -1)
      })
    })
    eq('not swept', Object.keys(SWEPT).filter(function (l) { return SWEPT[l].indexOf('half.go') >= 0 }), [])
    eq('command', (PROMPTS['task_A stop clean'] || '').indexOf(CLEAN) >= 0, true)
  },
  'a task taken up again throws away what an earlier pass left uncommitted and resumes at the stage that stopped': async function () {
    await stoppedAt('task_A review brief 1')
    eq('no stop clean', has('task_A stop clean'), false)
    DIRTY.push('half.go')
    CHOICES['task_A review 1 findings'] = ['f-one']
    LOG = []
    await runOnce()
    var clean = CALLS.indexOf('task_A take up clean')
    eq('cleaned before the review brief', clean >= 0 && clean < CALLS.indexOf('task_A review brief 1'), true)
    eq('not planned or built again', [has('task_A plan'), has('task_A B1'), has('task_A B2')], [false, false, false])
    eq('plan reused', LOG.indexOf('task_A: plan saved; reused, not planned again') >= 0, true)
    eq('fix built', has('task_A fix 1 F1'), true)
    eq('swept nothing', SWEPT['task_A fix 1 F1'], [])
    eq('fix waves', filesIn(tf('task_A', 1) + '/round-1/fix-waves/wave-1/output.json').indexOf('half.go'), -1)
    eq('command', (PROMPTS['task_A take up clean'] || '').indexOf(CLEAN) >= 0, true)
  },
  'a task resumes at its first stage with no saved output': async function () {
    FAIL['task_A review 1'] = true
    await runOnce()
    delete FAIL['task_A review 1']
    delete FS[tf('task_A', 1) + '/plan/output.json']
    await runOnce()
    eq('plan made again', has('task_A plan'), true)
  },
  'a later task the host stopped mid-wave is reviewed on its own commits after an earlier stopped task commits in the next pass': async function () {
    FAIL['task_A review 1'] = true
    await stoppedAt('task_B B2')
    delete FAIL['task_A review 1']
    CHOICES['task_A review 1 findings'] = ['f-one']
    await runOnce()
    eq('range', (FS[tf('task_B', 2) + '/round-1/review/input.json'] || {}).change, 'c2..c3 c4..HEAD')
    eq('reviewed', REVIEWED['task_B review 1'], ['task_B B1', 'task_B B2'])
  },
  'a later task is reviewed on its own commits when the host stops two passes in turn': async function () {
    FAIL['task_A review 1'] = true
    await stoppedAt('task_B B2')
    eq('open span saved with the plan', (FS[tf('task_B', 2) + '/spans/output.json'] || {}).spans, [{ from: 'c2', to: '' }])
    delete FAIL['task_A review 1']
    CHOICES['task_A review 1 findings'] = ['f-one']
    await stoppedAt('task_A review 2')
    eq('closed where the pass started', (FS[tf('task_B', 2) + '/spans/output.json'] || {}).spans, [{ from: 'c2', to: 'c3' }])
    await runOnce()
    eq('range', (FS[tf('task_B', 2) + '/round-1/review/input.json'] || {}).change, 'c2..c3 c4..HEAD')
    eq('reviewed', REVIEWED['task_B review 1'], ['task_B B1', 'task_B B2'])
  },
  'a new plan rebuilds its briefs even when ids match the old plan': async function () {
    FAIL['task_A review 1'] = true
    await runOnce()
    delete FAIL['task_A review 1']
    ;['plan', 'waves'].forEach(function (n) { delete FS[tf('task_A', 1) + '/' + n + '/output.json'] })
    PLANS.task_A = [{ id: 'B1', wave: 1, title: 'new', brief: 'new 1', model: 'sonnet', test: 't', bounds: { symbols: [], helperFiles: [], packages: [], files: ['f1'] } }]
    await runOnce()
    eq('new brief built', has('task_A B1'), true)
  },
  'the save tasks step makes its folder first': async function () {
    await runOnce()
    eq('mkdir', PROMPTS['save tasks'].indexOf("mkdir -p '" + RF + "/write-tasks' && printf") >= 0, true)
  },
  'a run whose tasks were not saved builds nothing': async function () {
    FAIL['save tasks'] = true
    var r = await runOnce()
    eq('finished', r.finished, false)
    eq('git', GIT, ['base'])
  },
  'a failed symbol save keeps the saved tasks: the re-run drafts nothing again': async function () {
    FAIL['save symbols'] = true
    var r = await runOnce()
    eq('run 1 finished', r.finished, false)
    eq('run 1 git', GIT, ['base'])
    delete FAIL['save symbols']
    r = await runOnce()
    eq('run 2 finished', r.finished, true)
    eq('no new drafts', CALLS.filter(function (c) { return /^(pre-planner|draft |accept )/.test(c) }), [])
    eq('commits once each', GIT.filter(function (c) { return / B\d$/.test(c) }).length, 6)
  },
  'a proposed task is refused before any of its stages, with its reason': async function () {
    STATUS.task_B = 'proposed'
    var r = await runOnce()
    eq('no stage call', CALLS.filter(function (c) { return /^task_B (contract|plan|B1)/.test(c) }), [])
    eq('one block', r.blocked.length, 1)
    eq('reason', r.blocked[0].task === 'task_B' && /task_B is proposed, not accepted/.test(r.blocked[0].reason), true)
    eq('others built', GIT.filter(function (c) { return / B\d$/.test(c) }), ['task_A B1', 'task_A B2', 'task_C B1', 'task_C B2'])
  },
  'a task accepted by the person or by the run is built': async function () {
    STATUS.task_A = 'accepted'
    var r = await runOnce()
    eq('finished', r.finished, true)
    eq('all built', GIT.filter(function (c) { return / B1$/.test(c) }), ['task_A B1', 'task_B B1', 'task_C B1'])
  },
  'a task the run wrote is built even when the check finds no product in its content': async function () {
    NOPRODUCT.task_B = true
    var r = await runOnce()
    eq('no block', r.blocked, [])
    eq('task_B built', has('task_B plan'), true)
    eq('finished', r.finished, true)
  },
  'a failed symbol save does not make the re-run block the saved tasks as naming no product': async function () {
    FAIL['save symbols'] = true
    NOPRODUCT.task_B = true
    await runOnce()
    delete FAIL['save symbols']
    var r = await runOnce()
    eq('no block', r.blocked, [])
    eq('task_B built', has('task_B plan'), true)
  },
  'a chain blocks every task below the blocked one': async function () {
    DEPS = { B: ['A'], C: ['B'] }
    STATUS.task_A = 'proposed'
    var r = await runOnce()
    eq('blocked', r.blocked.map(function (b) { return b.task }), ['task_A', 'task_B', 'task_C'])
    eq('nothing built', GIT, ['base'])
  },
  'a block saved by an earlier session stands on the re-run': async function () {
    DEPS = { C: ['B'] }
    CONTRA['task_B B1'] = ['dec_x']
    var r = await runOnce()
    eq('blocked', r.blocked.map(function (b) { return b.task }), ['task_B', 'task_C'])
    delete CONTRA['task_B B1']
    r = await runOnce()
    eq('still blocked', r.blocked.map(function (b) { return b.task }), ['task_B', 'task_C'])
    eq('task_C not built', has('task_C plan'), false)
  },
  'an outline whose draft failed blocks its dependents': async function () {
    FAIL['draft B'] = true
    DEPS = { C: ['B'] }
    var r = await runOnce()
    eq('blocked', r.blocked.map(function (b) { return b.task }), ['B', 'task_C'])
    eq('task_C not built', has('task_C plan'), false)
  },
  'a task whose review step failed is not accepted, and blocks its dependents': async function () {
    FAIL['review task_B (1)'] = true
    DEPS = { C: ['B'] }
    var r = await runOnce()
    eq('blocked', r.blocked.map(function (b) { return b.task }), ['task_B', 'task_C'])
    eq('task_C not built', has('task_C plan'), false)
  },
  'a pick in the plan contradicting an accepted record blocks the task': async function () {
    CONTRA['plan task_B'] = ['dec_x']
    var r = await runOnce()
    eq('reason', r.blocked.length === 1 && r.blocked[0].reason === "task_B: the run's pick contradicts dec_x", true)
    eq('no brief', has('task_B B1'), false)
  },
  'a pick in a brief contradicting an accepted record blocks the task': async function () {
    CONTRA['task_B B1'] = ['dec_x']
    var r = await runOnce()
    eq('reason', r.blocked.length === 1 && r.blocked[0].reason === "task_B: the run's pick contradicts dec_x", true)
    eq('no second brief', has('task_B B2'), false)
  },
  'a pick in the fix contradicting an accepted record blocks the task': async function () {
    CHOICES['task_B review 1 findings'] = ['f']
    CONTRA['task_B fix 1 F1'] = ['dec_x']
    var r = await runOnce()
    eq('reason', r.blocked.length === 1 && r.blocked[0].reason === "task_B: the run's pick contradicts dec_x", true)
  },
  'a contract resumed after three rounds with a ready report is accepted': async function () {
    withDraft('task_B')
    CONTRACT['task_B contract state'] = { ok: true, problem: '', state: 'proposed', plan: 'plan_task_B', priorRounds: 3, lastReport: 'Verdict: ready' }
    var r = await runOnce()
    eq('no block', r.blocked, [])
    eq('accepted', has('task_B accept contract'), true)
  },
  'a contract resumed after three rounds with a report not ready is blocked': async function () {
    withDraft('task_B')
    CONTRACT['task_B contract state'] = { ok: true, problem: '', state: 'proposed', plan: 'plan_task_B', priorRounds: 3, lastReport: 'Verdict: needs changes' }
    var r = await runOnce()
    eq('blocked', r.blocked.map(function (b) { return b.task }), ['task_B'])
  },
  'a review block the structured field misses is read from the report line': async function () {
    withDraft('task_B')
    CONTRACT['task_B contract review 1'] = { ok: true, problem: '', verdict: 'needs changes', report: 'Block: scope - x\nVerdict: needs changes', block: '', blockDetail: 'x' }
    var r = await runOnce()
    eq('reason', r.blocked.length === 1 && /go past the PRD's scope/.test(r.blocked[0].reason), true)
  },
  'a contract review that says it has no block is not blocked': async function () {
    var none = [['Block: none\nVerdict: ready', ''], ['Block: None.\nVerdict: ready', ''], ['Verdict: ready', 'none'], ['Verdict: ready', 'n/a']]
    for (var i = 0; i < none.length; i++) {
      reset()
      withDraft('task_B')
      CONTRACT['task_B contract review 1'] = { ok: true, problem: '', verdict: 'ready', report: none[i][0], block: none[i][1], blockDetail: '', findings: [] }
      var r = await runOnce()
      eq(JSON.stringify(none[i]), [r.blocked, has('task_B plan')], [[], true])
    }
  },
  'a review block that is none of trace, scope or interface is blocked as unclear': async function () {
    withDraft('task_B')
    CONTRACT['task_B contract review 1'] = { ok: true, problem: '', verdict: 'needs changes', report: 'Verdict: needs changes', block: 'other', blockDetail: 'x' }
    var r = await runOnce()
    eq('reason', r.blocked.length === 1 && /not one of trace, scope or interface/.test(r.blocked[0].reason), true)
  },
  'a task check that fails is not a block: the task is not built and the run is unfinished': async function () {
    FAIL['task_B task check'] = true
    var r = await runOnce()
    eq('no block', r.blocked, [])
    eq('unfinished', r.finished, false)
    eq('task_B not built', has('task_B plan'), false)
  },
  'a choice below the bar is noted in the brief\'s result and the run carries on': async function () {
    CHOICES['task_A B1'] = ['used a map']
    var r = await runOnce()
    eq('finished', r.finished, true)
    var out = FS[tf('task_A', 1) + '/waves/briefs/B1/output.json']
    eq('choices', out && out.result && out.result.choices, ['used a map'])
  },
  'a full test suite failure between waves is only logged': async function () {
    SUITE['task_A wave 1 suite'] = { ok: true, problem: '', passed: false, failures: [{ files: ['f1'], text: 'TestY fails' }] }
    var r = await runOnce()
    eq('logged', LOG.filter(function (l) { return l.indexOf('task_A: wave 1: full test suite failed: TestY fails') >= 0 }).length, 1)
    eq('B2 built', has('task_A B2'), true)
    eq('finished', r.finished, true)
  },
  'the full test suite must pass after a task\'s last wave': async function () {
    SUITE['task_A wave 2 suite'] = { ok: true, problem: '', passed: false, failures: [{ files: ['f2'], text: 'TestZ fails' }] }
    var r = await runOnce()
    var mine = r.blocked.filter(function (b) { return b.task === 'task_A' })
    eq('one block', mine.length, 1)
    eq('reason', mine[0].reason.indexOf('full test suite fails after its last wave') >= 0, true)
    eq('no slow tests', has('task_A slow tests 1'), false)
    eq('no review', has('task_A review 1'), false)
    eq('block kind', FS[tf('task_A', 1) + '/block/output.json'].kind, 'blocked')
  },
  'a passing suite after the last wave lets the task go on': async function () {
    await runOnce()
    var i = function (c) { return CALLS.indexOf(c) }
    eq('order', i('task_A wave 2 suite') >= 0 && i('task_A wave 2 suite') < i('task_A slow tests 1') && i('task_A slow tests 1') < i('task_A review 1'), true)
  },
  'a block stops its dependents and nothing else': async function () {
    DEPS = { C: ['B'] }
    STATUS.task_B = 'proposed'
    var r = await runOnce()
    eq('blocked', r.blocked.map(function (b) { return b.task }), ['task_B', 'task_C'])
    eq('reason', r.blocked[1].reason, 'task_C depends on blocked task task_B')
    eq('no task_C plan', has('task_C plan'), false)
    eq('task_A built', has('task_A B1'), true)
  },
  'a task with a scenario on no accepted requirement is blocked': async function () {
    REVIEWS.task_B = [{ verdict: 'needs changes', findings: ['f'], block: 'trace', blockDetail: 'scenario 2' }]
    var r = await runOnce()
    eq('reason', r.blocked.length === 1 && r.blocked[0].task === 'task_B' && /task_B doesn't trace to an accepted requirement: scenario 2/.test(r.blocked[0].reason), true)
    eq('no revise', has('revise task_B'), false)
    eq('not saved', FS[RF + '/write-tasks/tasks.json'].tasks, ['task_A', 'task_C'])
    eq('built', has('task_A B1') && has('task_C B1') && !has('task_B plan'), true)
  },
  'work past the PRD\'s scope is blocked': async function () {
    REVIEWS.task_B = [{ verdict: 'needs changes', findings: ['f'], block: 'scope', blockDetail: 'adds a cache' }]
    var r = await runOnce()
    eq('reason', r.blocked.length === 1 && /task_B goes past the PRD's scope: adds a cache/.test(r.blocked[0].reason), true)
    eq('no revise', has('revise task_B'), false)
    eq('task_A built', has('task_A B1'), true)
  },
  'a task still failing review after the third round is blocked with its last verdict and open findings': async function () {
    REVIEWS.task_B = [{ verdict: 'needs changes', findings: ['f1'] }, { verdict: 'needs changes', findings: ['f2'] }, { verdict: 'needs changes', findings: [findingOf('f3', false, '')] }]
    var r = await runOnce()
    eq('blocked', r.blocked.length === 1 && r.blocked[0].task === 'task_B' && r.blocked[0].reason === "task_B: review didn't settle it after the third round: a finding above low severity has no paste-in fix", true)
    eq('verdict', r.blocked[0].lastVerdict, 'needs changes')
    eq('findings', r.blocked[0].openFindings, ['f3 (no fix: no text to paste)'])
    eq('listed', part('Blocked tasks').indexOf("- task_B: task_B: review didn't settle it after the third round: a finding above low severity has no paste-in fix (last review verdict: needs changes)\n  - f3 (no fix: no text to paste)") >= 0, true)
    eq('no fixes pasted', has('apply fixes task_B'), false)
    eq('two revisions', CALLS.filter(function (c) { return c === 'revise task_B' }).length, 2)
    eq('task_A built', has('task_A B1'), true)
  },
  'a pick contradicting an accepted record blocks the task and its dependents': async function () {
    CONTRA.B = ['dec_x']
    DEPS = { C: ['B'] }
    var r = await runOnce()
    eq('blocked', r.blocked.map(function (b) { return b.task }), ['task_B', 'task_C'])
    eq('reason names the record', /dec_x/.test(r.blocked[0].reason), true)
    eq('no task_B or task_C plan', has('task_B plan') || has('task_C plan'), false)
    eq('task_A built', has('task_A B1'), true)
  },
  'a change contract with a public interface change the PRD doesn\'t call for is blocked with its task': async function () {
    withDraft('task_B')
    CONTRACT['task_B contract review 1'] = reviewOf('interface', 'adds an exported flag')
    var r = await runOnce()
    eq('blocked', r.blocked.length === 1 && r.blocked[0].task === 'task_B' && /plan_task_B changes a public interface the PRD doesn't call for: adds an exported flag/.test(r.blocked[0].reason), true)
    eq('no plan call', has('task_B plan'), false)
    eq('block saved', FS[tf('task_B', 2) + '/block/output.json'].blocked, true)
    eq('contract stage blocked', FS[tf('task_B', 2) + '/contract/output.json'].blocked, true)
    eq('built', has('task_A B1') && has('task_C B1'), true)
  },
  'a change contract past the PRD\'s scope is blocked': async function () {
    withDraft('task_B')
    CONTRACT['task_B contract review 1'] = reviewOf('scope', 'adds a cache')
    var r = await runOnce()
    eq('reason', r.blocked.length === 1 && /plan_task_B and task_B go past the PRD's scope: adds a cache/.test(r.blocked[0].reason), true)
    eq('no plan call', has('task_B plan'), false)
  },
  'a change contract on no accepted requirement is blocked': async function () {
    withDraft('task_B')
    CONTRACT['task_B contract review 1'] = reviewOf('trace', 'scenario 3')
    var r = await runOnce()
    eq('reason', r.blocked.length === 1 && /plan_task_B and task_B don't trace to an accepted requirement: scenario 3/.test(r.blocked[0].reason), true)
    eq('no plan call', has('task_B plan'), false)
  },
  'examples that still don\'t build before round three block the contract and its task': async function () {
    withDraft('task_B')
    ;[1, 2, 3].forEach(function (n) { CONTRACT['task_B pre-round check ' + n] = { ok: true, problem: '', passed: false, report: 'build failed ' + n } })
    DEPS = { C: ['B'] }
    var r = await runOnce()
    eq('blocked', r.blocked.map(function (b) { return b.task }), ['task_B', 'task_C'])
    eq('reason', /examples don't build/.test(r.blocked[0].reason), true)
    eq('verdict', r.blocked[0].lastVerdict, 'needs changes')
    eq('findings', r.blocked[0].openFindings, ['build failed 3'])
    eq('no review call', CALLS.filter(function (c) { return /task_B contract review \d$/.test(c) }), [])
    eq('no plan call', has('task_B plan'), false)
  },
  'review not settled after round three blocks the contract, keeping its last verdict and report': async function () {
    withDraft('task_B')
    ;[1, 2, 3].forEach(function (n) { CONTRACT['task_B contract review ' + n] = { ok: true, problem: '', verdict: 'needs changes', report: 'round ' + n + '\nVerdict: needs changes', block: '', blockDetail: '' } })
    var r = await runOnce()
    eq('reason', r.blocked.length === 1 && /plan_task_B and task_B: review didn't settle the change contract after the third round/.test(r.blocked[0].reason), true)
    eq('verdict', r.blocked[0].lastVerdict, 'needs changes')
    eq('report', r.blocked[0].openFindings, ['round 3\nVerdict: needs changes'])
    eq('no plan call', has('task_B plan'), false)
  },
  'each wave brief saves the commits whose Brief line names it, however they interleave': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2']), brief('B3', 1, ['f3'])]
    BRIEFLINE['task_A B1'] = 'B3'; BRIEFLINE['task_A B2'] = 'B1'; BRIEFLINE['task_A B3'] = 'B2'
    FILES['task_A B1'] = ['f3']; FILES['task_A B2'] = ['f1']; FILES['task_A B3'] = ['f2']
    await runOnce()
    var idx = function (e) { return 'c' + GIT.indexOf(e) }
    var saved = function (id) { return FS[tf('task_A', 1) + '/waves/briefs/' + id + '/output.json'].commits }
    eq('B1', saved('B1'), [idx('task_A B2')])
    eq('B2', saved('B2'), [idx('task_A B3')])
    eq('B3', saved('B3'), [idx('task_A B1')])
    eq('wave record', FS[tf('task_A', 1) + '/waves/wave-1/output.json'].commits.length, 3)
  },
  'the commits a brief saves come from git, not from what its implementer reported': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2'])]
    REPORTED['task_A B1'] = []; REPORTED['task_A B2'] = ['bogus']
    await runOnce()
    var saved = function (id) { return FS[tf('task_A', 1) + '/waves/briefs/' + id + '/output.json'].commits }
    eq('B1', saved('B1'), ['c' + GIT.indexOf('task_A B1')])
    eq('B2', saved('B2'), ['c' + GIT.indexOf('task_A B2')])
  },
  'an edit brief cut short with commits but no report gets a fallback report from git': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    CUT['task_A B1'] = 2; CUT['task_A B1 restart'] = 0
    await runOnce()
    var r = FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'].result
    eq('written by', r.writtenBy, 'build')
    eq('commits', r.commits, ['c1', 'c2'])
    eq('problem', r.problem, 'no report: the implementer stopped without one; its commits, from git: c1, c2')
  },
  'an edit brief cut short with no commits gets a report saying so': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    CUT['task_A B1'] = 0; CUT['task_A B1 restart'] = 0
    await runOnce()
    var r = FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'].result
    eq('written by', r.writtenBy, 'build')
    eq('commits', r.commits, [])
    eq('problem', r.problem, 'no report: the implementer stopped without one, and the brief made no commits')
  },
  'a brief that fails its gate gets one fresh restart with the gate output and the old diff': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    GATE['task_A B1 gate test'] = [{ ok: true, problem: '', passed: false, failures: [{ files: ['f1'], text: 'TestOne fails' }] }, { ok: true, problem: '', passed: true, failures: [] }]
    await runOnce()
    var o = FS[tf('task_A', 1) + '/waves/briefs/B1/output.json']
    eq('first attempt once', CALLS.filter(function (c) { return c === 'task_A B1' }).length, 1)
    eq('restart once', CALLS.filter(function (c) { return c === 'task_A B1 restart' }).length, 1)
    eq('agent type', OPTS['task_A B1 restart'].agentType, 'foreman:implementer')
    var p = PROMPTS['task_A B1 restart']
    eq('failure text', p.indexOf('TestOne fails') >= 0, true)
    eq('old diff', p.indexOf('log -p <range> ^c0 -- f1, run for each of the ranges c0..HEAD in turn') >= 0, true)
    eq('first commits', p.indexOf('commits, on the branch: c1;') >= 0, true)
    eq('log', LOG.filter(function (l) { return l.indexOf('task_A: brief B1 restart: ') === 0 }).length, 1)
    eq('gatePassed', o.gatePassed, true)
    eq('restarts', o.restarts, 1)
  },
  'a brief that hits its turn cap gets one fresh restart': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    CUT['task_A B1'] = 1
    await runOnce()
    var p = PROMPTS['task_A B1 restart']
    eq('restart ran', has('task_A B1 restart'), true)
    eq('report from the build', p.indexOf('written by the build') >= 0, true)
    eq('commit', p.indexOf('c1') >= 0, true)
    eq('log', LOG.filter(function (l) { return l.indexOf('task_A: brief B1 restart: no report') === 0 }).length, 1)
    eq('gatePassed', FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'].gatePassed, true)
  },
  'a brief that ends without a report and made no commits goes to its restart': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    CUT['task_A B1'] = 0
    await runOnce()
    eq('restart ran', has('task_A B1 restart'), true)
    eq('prompt', PROMPTS['task_A B1 restart'].indexOf('the brief made no commits') >= 0, true)
    eq('commits none', PROMPTS['task_A B1 restart'].indexOf('commits, on the branch: none;') >= 0, true)
  },
  'a brief gets one restart in all': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    CUT['task_A B1'] = 1
    GATE['task_A B1 gate test'] = { ok: true, problem: '', passed: false, failures: [{ files: ['f1'], text: 'TestOne fails' }] }
    var r = await runOnce()
    var o = FS[tf('task_A', 1) + '/waves/briefs/B1/output.json']
    eq('restart once', CALLS.filter(function (c) { return c === 'task_A B1 restart' }).length, 1)
    eq('restarts', o.restarts, 1)
    eq('gatePassed', o.gatePassed, false)
    eq('blocked', r.blocked.map(function (b) { return b.task }), ['task_A'])
  },
  'a re-run does not give a brief a new restart': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    GATE['task_A B1 gate test'] = { ok: true, problem: '', passed: false, failures: [{ files: ['f1'], text: 'TestOne fails' }] }
    await runOnce()
    CALLS.length = 0
    delete FS[tf('task_A', 1) + '/block/output.json']
    await runOnce()
    eq('no first attempt', has('task_A B1'), false)
    eq('no restart', has('task_A B1 restart'), false)
    eq('goes to the planner', has('task_A B1 recut'), true)
    eq('log', LOG.filter(function (l) { return l === 'task_A: brief B1 failed after its restart; not restarted again' }).length, 1)
    eq('still failed', FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'].gatePassed, false)
  },
  'a brief that fails after its restart goes back to the planner': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    GATE['task_A B1 gate test'] = [
      { ok: true, problem: '', passed: false, failures: [{ files: ['f1'], text: 'TestOne fails' }] },
      { ok: true, problem: '', passed: false, failures: [{ files: ['f1'], text: 'TestOne fails' }] },
      { ok: true, problem: '', passed: true, failures: [], changed: [] }
    ]
    RECUT['task_A B1 recut'] = { ok: true, problem: '', cut: true, reason: 'split it', brief: brief('B1', 1, ['f1']) }
    var r = await runOnce()
    eq('planner called', has('task_A B1 recut'), true)
    eq('recut prompt holds the gate failure', PROMPTS['task_A B1 recut'].indexOf('TestOne fails') >= 0, true)
    eq('recut prompt holds the old diff', PROMPTS['task_A B1 recut'].indexOf('log -p <range> ^c0 -- f1, run for each of the ranges c0..HEAD in turn') >= 0, true)
    eq('re-cut brief built', has('task_A B1 recut implement'), true)
    eq('no block', r.blocked, [])
    eq('B1 passed', FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'].gatePassed, true)
  },
  'a task whose brief the planner can\'t re-cut blocks as unbuildable': async function () {
    DEPS = { B: ['A'] }
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    GATE['task_A B1 gate test'] = { ok: true, problem: '', passed: false, failures: [{ files: ['f1'], text: 'TestOne fails' }] }
    var r = await runOnce()
    var a = r.blocked.find(function (b) { return b.task === 'task_A' })
    eq('task_A blocked', !!a, true)
    eq('reason', a.reason, 'task_A: unbuildable: brief B1 failed after its restart; last gate output: test failed: TestOne fails; planner: fake: no re-cut')
    eq('task_B dependent', r.blocked.some(function (b) { return b.task === 'task_B' }), true)
    eq('task_C built', has('task_C B1'), true)
  },
  'a re-run restarts a failed brief that has not used its restart': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    GATE['task_A B1 gate test'] = { ok: true, problem: '', passed: false, failures: [{ files: ['f1'], text: 'TestOne fails' }] }
    await runOnce()
    // stands for a stop before the restart
    FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'].restarts = 0
    delete FS[tf('task_A', 1) + '/block/output.json']
    delete GATE['task_A B1 gate test']
    var r = await runOnce()
    eq('no first attempt', has('task_A B1'), false)
    eq('restart ran', has('task_A B1 restart'), true)
    eq('saved failure', PROMPTS['task_A B1 restart'].indexOf('TestOne fails') >= 0, true)
    eq('finished', r.finished, true)
    eq('restarts', FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'].restarts, 1)
  },
  'a contract wrong report goes to the planner and keeps the restart': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    CWRONG['task_A B1'] = 'the signature differs'
    GATE['task_A B1 gate test'] = [
      { ok: true, problem: '', passed: false, failures: [{ files: ['f1'], text: 'TestOne fails' }] },
      { ok: true, problem: '', passed: true, failures: [], changed: [] }
    ]
    var r = await runOnce()
    eq('planner before restart', CALLS.indexOf('task_A B1 misfit recut') >= 0 && CALLS.indexOf('task_A B1 misfit recut') < CALLS.indexOf('task_A B1 restart'), true)
    eq('re-cut built', has('task_A B1 recut implement'), true)
    eq('restart ran', has('task_A B1 restart'), true)
    eq('log', LOG.filter(function (l) { return l === 'task_A: brief B1 contract wrong: the planner re-cut the brief' }).length, 1)
    eq('planner agent', OPTS['task_A B1 misfit recut'].agentType, 'foreman:planner')
    eq('count', FS[tf('task_A', 1) + '/contract-wrong/output.json'].count, 1)
    eq('actions', FS[tf('task_A', 1) + '/contract-wrong/output.json'].actions, ['recut'])
    eq('no block', r.blocked, [])
    eq('B1 passed', FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'].gatePassed, true)
  },
  'contract wrong text without the flag is not a report': async function () {
    var texts = ['none', 'n/a', 'the signature differs', '']
    for (var i = 0; i < texts.length; i++) {
      reset()
      CWTEXT['task_A B1'] = texts[i]
      CWTEXT['task_A B2'] = texts[i]
      var r = await runOnce()
      eq(texts[i] + ': planner not asked', has('task_A B1 misfit recut'), false)
      eq(texts[i] + ': no block', r.blocked, [])
      eq(texts[i] + ': finished', r.finished, true)
    }
  },
  'a flagged contract wrong report with no reason counts, as no reason given': async function () {
    CWRONG['task_A B1'] = ''
    MISFIT['task_A B1 misfit recut'] = { ok: true, problem: '', action: 'revise', reason: 'no cut' }
    var r = await runOnce()
    eq('planner given it', PROMPTS['task_A B1 misfit recut'].indexOf('The report: no reason given') >= 0, true)
    eq('reason', r.blocked[0].reason, "task_A: contract broken: brief B1 reported 'contract wrong' (no reason given); the planner says the change contract needs revising: no cut")
  },
  'a contract wrong failure saved before the flag is not a report on a re-run': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    CWRONG['task_A B1'] = 'none'
    await stoppedAt('task_A B1 misfit recut')
    var out = FS[tf('task_A', 1) + '/waves/briefs/B1/output.json']
    eq('counted', FS[tf('task_A', 1) + '/contract-wrong/output.json'].count, 1)
    out.result.contractWrong = 'none'
    delete out.result.contractWrongWhy
    delete CWRONG['task_A B1']
    var r = await runOnce()
    eq('brief built again', has('task_A B1'), true)
    eq('planner not asked', has('task_A B1 misfit recut'), false)
    eq('no block', r.blocked, [])
    // a real report later is the first, not the second
    reset()
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    CWRONG['task_A B1'] = 'none'
    await stoppedAt('task_A B1 misfit recut')
    FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'].result.contractWrong = 'none'
    CWRONG['task_A B1'] = 'the signature differs'
    r = await runOnce()
    eq('planner asked', has('task_A B1 misfit recut'), true)
    eq('not blocked as a second report', r.blocked, [])
  },
  'a second contract wrong report on a task blocks it as contract broken': async function () {
    DEPS = { B: ['A'] }
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 2, ['f2'])]
    CWRONG['task_A B1'] = 'first misfit'
    CWRONG['task_A B2'] = 'second misfit'
    var r = await runOnce()
    var a = r.blocked.find(function (b) { return b.task === 'task_A' })
    eq('task_A blocked', !!a, true)
    eq('reason', a && a.reason, "task_A: contract broken: a second 'contract wrong' report, from brief B2: second misfit")
    eq('kind', a && a.kind, 'blocked')
    eq('task_B dependent', r.blocked.some(function (b) { return b.task === 'task_B' }), true)
    eq('task_C built', has('task_C B1'), true)
    eq('B2 not re-cut', has('task_A B2 misfit recut'), false)
  },
  'a planner that declines or fails a contract wrong report blocks the task as contract broken': async function () {
    CWRONG['task_A B1'] = 'the signature differs'
    MISFIT['task_A B1 misfit recut'] = { ok: true, problem: '', action: 'decline', reason: 'cannot say' }
    var r = await runOnce()
    eq('reason', r.blocked[0].reason, "task_A: contract broken: brief B1 reported 'contract wrong' (the signature differs); the planner could not re-cut it: cannot say")
    eq('actions', FS[tf('task_A', 1) + '/contract-wrong/output.json'].actions, ['declined'])
    eq('no restart', has('task_A B1 restart'), false)
  },
  'a contract wrong re-cut that is built logs and saves recut': async function () {
    CWRONG['task_A B1'] = 'the signature differs'
    var r = await runOnce()
    eq('actions', FS[tf('task_A', 1) + '/contract-wrong/output.json'].actions, ['recut'])
    eq('no block', r.blocked, [])
  },
  'after a contract wrong re-cut that fails its gate, the restart and gate use the re-cut brief': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    CWRONG['task_A B1'] = 'the signature differs'
    MISFIT['task_A B1 misfit recut'] = { ok: true, problem: '', action: 'recut', reason: 'new cut', brief: Object.assign(brief('B1', 1, ['f1']), { title: 'redone', test: 'go test ./recut' }) }
    GATE['task_A B1 gate test'] = [
      { ok: true, problem: '', passed: false, failures: [{ files: ['f1'], text: 'TestOne fails' }] },
      { ok: true, problem: '', passed: true, failures: [], changed: [] }
    ]
    var r = await runOnce()
    eq('restart ran', has('task_A B1 restart'), true)
    eq('restart prompt holds the re-cut test', PROMPTS['task_A B1 restart'].indexOf('go test ./recut') >= 0, true)
    eq('no block', r.blocked, [])
  },
  'a stop inside a restart gives no second restart on a re-run': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    GATE['task_A B1 gate test'] = { ok: true, problem: '', passed: false, failures: [{ files: ['f1'], text: 'TestOne fails' }] }
    var key = tf('task_A', 1) + '/waves/briefs/B1/output.json', snap
    HOOKS['task_A B1 restart'] = function () { snap = JSON.parse(JSON.stringify(FS[key])) }
    await runOnce()
    eq('restart counted before it runs', snap.restarts, 1)
    // a stop inside the restart leaves that record as the brief's last
    FS[key] = snap
    delete HOOKS['task_A B1 restart']
    CALLS.length = 0
    delete FS[tf('task_A', 1) + '/block/output.json']
    await runOnce()
    eq('no second restart', has('task_A B1 restart'), false)
    eq('goes to the planner', has('task_A B1 recut'), true)
  },
  'a contract wrong report from a re-cut brief goes to the planner': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    GATE['task_A B1 gate test'] = { ok: true, problem: '', passed: false, failures: [{ files: ['f1'], text: 'TestOne fails' }] }
    RECUT['task_A B1 recut'] = { ok: true, problem: '', cut: true, reason: 'split it', brief: brief('B1', 1, ['f1']) }
    CWRONG['task_A B1 recut implement'] = 'the re-cut does not fit'
    var r = await runOnce()
    eq('planner asked about the contract', has('task_A B1 misfit recut'), true)
    eq('not blocked as unbuildable', r.blocked.some(function (b) { return /unbuildable/.test(b.reason) }), false)
  },
  'a task whose built re-cut also fails blocks naming the re-cut': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    GATE['task_A B1 gate test'] = { ok: true, problem: '', passed: false, failures: [{ files: ['f1'], text: 'TestOne fails' }] }
    RECUT['task_A B1 recut'] = { ok: true, problem: '', cut: true, reason: 'split it', brief: brief('B1', 1, ['f1']) }
    var r = await runOnce()
    eq('reason ends', /planner: the planner's re-cut \(split it\) also failed$/.test(r.blocked[0].reason), true)
  },
  'every agent the build runs has a turn cap and a warning round, listed in the result': async function () {
    var r = await runOnce()
    var names = Object.keys(r.turnCaps).sort()
    eq('agents', names, ['foreman:change-contract-drafter', 'foreman:implementer', 'foreman:planner', 'foreman:pre-planner', 'foreman:task-drafter', 'foreman:task-reviewer'])
    names.forEach(function (n) { eq(n + ' warns before its cap', r.turnCaps[n].warnAt < r.turnCaps[n].maxTurns, true) })
  },
  'a re-run keeps the task\'s contract wrong count': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    CWRONG['task_A B1'] = 'the signature differs'
    MISFIT['task_A B1 misfit recut'] = { ok: true, problem: '', action: 'revise', reason: 'no cut' }
    await runOnce()
    var cf = tf('task_A', 1) + '/contract-wrong/output.json'
    eq('count saved', FS[cf].count, 1)
    // the planner is asked again on a re-run, without counting again
    delete MISFIT['task_A B1 misfit recut']
    delete FS[tf('task_A', 1) + '/block/output.json']
    var r = await runOnce()
    eq('first attempt not rebuilt', has('task_A B1'), false)
    eq('planner asked again', has('task_A B1 misfit recut'), true)
    eq('count still 1', FS[cf].count, 1)
    eq('re-cut built', has('task_A B1 recut implement'), true)
    eq('not blocked', r.blocked, [])
  },
  'a commit with no Brief line and no single owner, or naming no brief of the wave, is logged and unassigned': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2'])]
    BRIEFLINE['task_A B1'] = ''; FILES['task_A B1'] = ['f1', 'f2']; BRIEFLINE['task_A B2'] = 'B9'
    await runOnce()
    eq('log', LOG.filter(function (l) { return l.indexOf('belongs to no brief') >= 0 }).length, 2)
    eq('B1 commits', FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'].commits, [])
    eq('B1 passed', FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'].gatePassed, true)
  },
  'the gate runs its steps in order and stops at the first that fails': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    GATE['task_A B1 gate format'] = { ok: true, problem: '', passed: false, failures: [{ files: ['f1'], text: 'f1 is not formatted' }] }
    await runOnce()
    var o = FS[tf('task_A', 1) + '/waves/briefs/B1/output.json']
    eq('gatePassed', o.gatePassed, false)
    eq('problem', o.problem.indexOf('f1 is not formatted') >= 0, true)
    eq('format logged, once for the brief and once for its restart', LOG.filter(function (l) { return l.indexOf('task_A: brief B1 gate format: failed') === 0 }).length, 2)
    ;['build', 'check', 'test'].forEach(function (n) { eq('no ' + n, has('task_A B1 gate ' + n), false) })
    eq('api ran', has('task_A B1 gate api'), true)
    eq('no build log', LOG.filter(function (l) { return l.indexOf('task_A: brief B1 gate build') === 0 }).length, 0)
  },
  'a brief that passes every step passes its gate, the steps run in order': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    await runOnce()
    var o = FS[tf('task_A', 1) + '/waves/briefs/B1/output.json']
    eq('calls', CALLS.filter(function (c) { return /^task_A B1 gate (format|build|check|api|test)$/.test(c) }).map(function (c) { return c.split(' ')[3] }), ['format', 'build', 'check', 'test', 'api'])
    eq('log', LOG.filter(function (l) { return l.indexOf('task_A: brief B1 gate ') === 0 }).map(function (l) { return l.split(' ')[4].replace(':', '') }), ['format', 'build', 'check', 'test', 'api'])
    eq('gatePassed', o.gatePassed, true)
    eq('steps', o.gate.map(function (x) { return x.step + ':' + x.result }), ['format:passed', 'build:passed', 'check:passed', 'test:passed'])
  },
  'a failure that names only another brief\'s files is not counted, and the brief is gated again on the wave\'s final commit': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2'])]
    GATE['task_A B1 gate test'] = { ok: true, problem: '', passed: false, failures: [{ files: ['f2'], text: 'TestTwo fails in f2' }] }
    var r = await runOnce()
    eq('B1 gatePassed', FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'].gatePassed, true)
    eq('regate checkout', has('task_A B1 regate checkout'), true)
    eq('final commit', PROMPTS['task_A B1 regate checkout'].indexOf('--detach /ws/.worktrees/R-gate-task_A-B1 c2') >= 0, true)
    eq('logged', LOG.filter(function (l) { return l.indexOf('task_A: brief B1 gate test: not counted: TestTwo fails in f2') >= 0 }).length, 1)
    eq('finished', r.finished, true)
  },
  'a failure that also names the brief\'s own file is counted': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2'])]
    GATE['task_A B1 gate test'] = { ok: true, problem: '', passed: false, failures: [{ files: ['f1', 'f2'], text: 'TestBoth fails' }] }
    await runOnce()
    var o = FS[tf('task_A', 1) + '/waves/briefs/B1/output.json']
    eq('gatePassed', o.gatePassed, false)
    eq('problem', o.problem.indexOf('TestBoth fails') >= 0, true)
    eq('no regate', has('task_A B1 regate checkout'), false)
  },
  'a failing step that names no file counts against the brief': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2'])]
    GATE['task_A B1 gate build'] = { ok: true, problem: '', passed: false, failures: [] }
    await runOnce()
    eq('gatePassed', FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'].gatePassed, false)
    eq('no check', has('task_A B1 gate check'), false)
  },
  'a brief failing its regate fails': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2'])]
    GATE['task_A B1 gate test'] = { ok: true, problem: '', passed: false, failures: [{ files: ['f2'], text: 'TestTwo fails in f2' }] }
    GATE['task_A B1 regate test'] = { ok: true, problem: '', passed: false, failures: [{ files: ['f1'], text: 'TestOne fails' }] }
    var r = await runOnce()
    var o = FS[tf('task_A', 1) + '/waves/briefs/B1/output.json']
    eq('gatePassed', o.gatePassed, false)
    eq('problem', o.problem.indexOf("regate on the wave's final commit") === 0, true)
    eq('finished', r.finished, false)
  },
  'an exported change the bounds name, or one in another brief\'s file, passes the api step': async function () {
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [brief('B0', 0, ['f0']), { id: 'B1', wave: 1, title: 't', brief: 'do 1', model: 'sonnet', test: 't', bounds: { symbols: [{ name: 'p.Foo', op: 'add' }], helperFiles: [], packages: [], files: ['f1'] } }]
    GATE['task_A B1 gate api'] = { ok: true, problem: '', passed: true, failures: [], changed: [{ name: 'example.com/p.Foo', file: 'f1' }, { name: 'example.com/p.Qux', file: 'f9' }] }
    await runOnce()
    eq('gatePassed', FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'].gatePassed, true)
  },
  'the api step diffs the tables from the wave\'s start': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    await runOnce()
    var pr = PROMPTS['task_A B1 gate api']
    eq('start', pr.indexOf('--detach /ws/.worktrees/R-gate-task_A-B1-start c0') >= 0, true)
    eq('diff', pr.indexOf('mason symbols diff') >= 0, true)
  },
  'the gate runs on a throwaway checkout of the brief\'s last commit and removes it': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 1, ['f2'])]
    await runOnce()
    eq('commit', PROMPTS['task_A B1 gate checkout'].indexOf('--detach /ws/.worktrees/R-gate-task_A-B1 c1') >= 0, true)
    eq('dir', PROMPTS['task_A B1 gate build'].indexOf('In /ws/.worktrees/R-gate-task_A-B1') >= 0, true)
    eq('cleanup after test', CALLS.indexOf('task_A B1 gate cleanup') > CALLS.indexOf('task_A B1 gate test'), true)
    eq('checkouts', CHECKOUTS, [])
  },
  'a step with no toolset command is skipped, and the test step falls back to the brief\'s test command': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    TOOLS.task_A = []
    await runOnce()
    eq('passed', FS[tf('task_A', 1) + '/waves/briefs/B1/output.json'].gatePassed, true)
    eq('skipped', LOG.indexOf('task_A: brief B1 gate format: skipped: no toolset command') >= 0, true)
    eq('test command', PROMPTS['task_A B1 gate test'].indexOf('sh -c: t') >= 0, true)
  },
  'wave 0 passes when its tests build and fail': async function () {
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [brief('B0', 0, ['t.go']), brief('B1', 1, ['f1'])]
    WAVE0.task_A = { ok: true, problem: '', builds: true, ran: 2, passed: [] }
    await runOnce()
    eq('B0 passed', FS[tf('task_A', 1) + '/waves/briefs/B0/output.json'].gatePassed, true)
    eq('wave 1 built', has('task_A B1'), true)
    eq('wave 0 check runs on the checkout', PROMPTS['task_A B0 wave 0 check'].indexOf('/ws/.worktrees/R-gate-task_A-B0') >= 0, true)
  },
  'wave 0 fails when its tests do not build, and the task stops before wave 1': async function () {
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [brief('B0', 0, ['t.go']), brief('B1', 1, ['f1'])]
    WAVE0.task_A = { ok: true, problem: '', builds: false, ran: 0, passed: [] }
    await runOnce()
    var o = FS[tf('task_A', 1) + '/waves/briefs/B0/output.json']
    eq('failed', o.gatePassed, false)
    eq('problem', o.problem, "wave 0's tests don't build")
    eq('wave 1 not built', has('task_A B1'), false)
  },
  'wave 0 fails when one of its tests passes': async function () {
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [brief('B0', 0, ['t.go']), brief('B1', 1, ['f1'])]
    WAVE0.task_A = { ok: true, problem: '', builds: true, ran: 2, passed: ['TestX'] }
    await runOnce()
    var o = FS[tf('task_A', 1) + '/waves/briefs/B0/output.json']
    eq('failed', o.gatePassed, false)
    eq('problem', o.problem, "wave 0's test TestX passes")
    eq('wave 1 not built', has('task_A B1'), false)
  },
  'a listed measurement runs on the contract\'s packages before the plan and the planner reads it': async function () {
    MEASURE.task_A = { ok: true, problem: '', contract: 'plan_a', folders: ['a', 'b'], command: 'mutate ./...' }
    await runOnce()
    eq('time limit', PROMPTS['task_A measure run'].indexOf('mason time-limit 60m') >= 0, true)
    eq('command per folder', PROMPTS['task_A measure run'].indexOf('mutate ./a; mutate ./b') >= 0, true)
    eq('no ./...', PROMPTS['task_A measure run'].indexOf('./...') < 0, true)
    eq('before plan', CALLS.indexOf('task_A measure run') >= 0 && CALLS.indexOf('task_A measure run') < CALLS.indexOf('task_A plan'), true)
    eq('planner reads it', PROMPTS['task_A plan'].indexOf('- slow measurement: ' + tf('task_A', 1) + '/measure/results.txt') >= 0, true)
  },
  'no measure tool, no measurement': async function () {
    MEASURE.task_A = { ok: true, problem: '', contract: 'plan_a', folders: ['a'], command: '' }
    await runOnce()
    eq('not run', has('task_A measure run'), false)
    eq('ran', FS[tf('task_A', 1) + '/measure/output.json'].ran, false)
    eq('planner prompt', PROMPTS['task_A plan'].indexOf('- slow measurement: none') >= 0, true)
  },
  'a task with no change contract gets no measurement': async function () {
    MEASURE.task_A = { ok: true, problem: '', contract: '', folders: [], command: 'mutate ./...' }
    await runOnce()
    eq('not run', has('task_A measure run'), false)
    eq('ran', FS[tf('task_A', 1) + '/measure/output.json'].ran, false)
    eq('planner prompt', PROMPTS['task_A plan'].indexOf('slow measurement: none') >= 0, true)
  },
  'a contract pick contradicting an accepted record blocks the task': async function () {
    withDraft('task_B')
    CONTRACT['task_B draft contract'] = { ok: true, problem: '', noSymbols: false, plan: 'plan_task_B', decisions: ['dec_n'], contradicts: ['dec_x'] }
    var r = await runOnce()
    eq('reason', r.blocked.length === 1 && r.blocked[0].reason === "task_B: the change contract's pick contradicts dec_x", true)
    eq('no review', has('task_B contract review 1'), false)
    eq('task_A built', has('task_A B1'), true)
  },
  'the slow step runs after the last wave and before the review, and no brief or planner runs it': async function () {
    CHOICES['task_A review 1 findings'] = ['f-one']
    await runOnce()
    var i = function (c) { return CALLS.indexOf(c) }
    eq('order', i('task_A wave 2 suite') >= 0 && i('task_A wave 2 suite') < i('task_A slow tests 1') && i('task_A slow tests 1') < i('task_A review 1'), true)
    var told = 0
    CALLS.forEach(function (L) {
      if (!/ [BF]\d$/.test(L) && !/^task_\w+ plan$/.test(L) && !/ fix plan \d+$/.test(L)) return
      told++
      eq(L + ' runs no slow test', /no slow test/.test(PROMPTS[L]), true)
      eq(L + ' test command does not select slow', /-tags[= ]\S*slow|test-slow/.test(PROMPTS[L].split('\n').filter(function (l) { return l.indexOf('Test command') === 0 }).join('')), false)
    })
    eq('briefs and planners seen', told > 4 && has('task_A fix plan 1') && has('task_A fix 1 F1'), true)
  },
  'each review round runs the slow step once': async function () {
    CHOICES['task_A review 1 findings'] = ['f-one', 'f-two']
    FIXPLANS['task_A fix plan 1'] = [brief('F1', 1, ['fx1']), brief('F2', 2, ['fx2'])]
    await runOnce()
    var n = function (c) { return CALLS.filter(function (x) { return x === c }).length }
    var i = function (c) { return CALLS.indexOf(c) }
    eq('slow 1 once', n('task_A slow tests 1'), 1)
    eq('slow 2 once', n('task_A slow tests 2'), 1)
    eq('slow 3 never', n('task_A slow tests 3'), 0)
    eq('slow 1 before review 1', i('task_A slow tests 1') < i('task_A review 1'), true)
    eq('slow 2 after the last fix wave', i('task_A fix 1 wave 2 suite') >= 0 && i('task_A fix 1 wave 2 suite') < i('task_A slow tests 2'), true)
    eq('slow 2 before review 2', i('task_A slow tests 2') < i('task_A review 2'), true)
    eq('none between the fix waves or per brief', CALLS.slice(i('task_A review 1'), i('task_A slow tests 2')).filter(function (c) { return c.indexOf('slow tests') >= 0 }), [])
  },
  'the slow step runs under the time limit and a stop is a finding to fix': async function () {
    SLOW['task_A slow tests 1'] = { ok: true, problem: '', summary: 'cut off', passed: false, stopped: true }
    await runOnce()
    eq('time limit', PROMPTS['task_A slow tests 1'].indexOf('mason time-limit 60m') >= 0, true)
    eq('stop is a finding', PROMPTS['task_A fix plan 1'].indexOf('stopped at the time limit') >= 0, true)
  },
  'review findings are cut into fix briefs that run in waves through the gate': async function () {
    CHOICES['task_A review 1 findings'] = ['f-one', 'f-two']
    await runOnce()
    var fp = PROMPTS['task_A fix plan 1']
    eq('fix plan holds both', fp.indexOf('f-one') >= 0 && fp.indexOf('f-two') >= 0, true)
    ;['F1', 'F2'].forEach(function (b) {
      var L = 'task_A fix 1 ' + b
      eq(L + ' implementer', has(L), true)
      eq(L + ' checkout', has(L + ' gate checkout'), true)
      eq(L + ' gate steps', DEFAULT_TOOLS.every(function (t) { return has(L + ' gate ' + t.name) }), true)
    })
    eq('wave start and suite', has('task_A fix 1 wave 1 start') && has('task_A fix 1 wave 1 commits') && has('task_A fix 1 wave 1 suite'), true)
    eq('no implementer holds both', ['task_A fix 1 F1', 'task_A fix 1 F2'].filter(function (L) { return PROMPTS[L].indexOf('f-one') >= 0 && PROMPTS[L].indexOf('f-two') >= 0 }), [])
    eq('F1 holds its finding', PROMPTS['task_A fix 1 F1'].indexOf('f-one') >= 0, true)
    eq('F2 holds its finding', PROMPTS['task_A fix 1 F2'].indexOf('f-two') >= 0, true)
  },
  'the review brief holds the low-severity definition and the slow step result': async function () {
    SLOW['task_A slow tests 1'] = { ok: true, problem: '', summary: 'image tests ran', passed: true, stopped: false }
    await runOnce()
    var rb = PROMPTS['task_A review brief 1']
    eq('low severity defined', rb.indexOf('is low severity; the reviewer returns it in deferred') >= 0, true)
    eq('slow summary', rb.indexOf('image tests ran (passed)') >= 0, true)
  },
  'the slow command is quoted into the time-limit line': async function () {
    SLOWCMD['task_A slow command 1'] = "go test -run 'A B' ./..."
    await runOnce()
    eq('quoted', PROMPTS['task_A slow tests 1'].indexOf("mason time-limit 60m 'go test -run '\\''A B'\\'' ./...'") >= 0, true)
  },
  'a guide with no slow command runs no slow tests and passes': async function () {
    SLOWCMD['task_A slow command 1'] = ''
    await runOnce()
    eq('no slow tests step', has('task_A slow tests 1'), false)
    eq('saved passed', FS[tf('task_A', 1) + '/round-1/slow-tests/output.json'].passed, true)
  },
  'a fix plan with a wave 0 brief fails the plan and the run stops': async function () {
    CHOICES['task_A review 1 findings'] = ['f-one']
    FIXPLANS['task_A fix plan 1'] = [brief('F1', 0, ['fx1'])]
    var r = await runOnce()
    var o = FS[tf('task_A', 1) + '/round-1/fix-plan/output.json']
    eq('not ok', o.ok, false)
    eq('problem', o.problem, 'fix brief F1: wave 0; fix briefs start at wave 1')
    eq('no fix brief ran', has('task_A fix 1 F1'), false)
    eq('not finished', r.finished, false)
  },
  'a fix plan with no briefs fails and names the open findings': async function () {
    CHOICES['task_A review 1 findings'] = ['f-one']
    FIXPLANS['task_A fix plan 1'] = []
    CHOICES['task_A fix plan 1 notes'] = ['a note']
    var r = await runOnce()
    var o = FS[tf('task_A', 1) + '/round-1/fix-plan/output.json']
    eq('not ok', o.ok, false)
    eq('names the finding', o.problem.indexOf('findings left open: f-one') >= 0, true)
    eq('no second round', has('task_A slow tests 2'), false)
    eq('not finished', r.finished, false)
    eq('notes on line', fixPlanLineOf(1).notes, ['a note'])
  },
  'a fix plan with briefs and notes and no gap builds its briefs': async function () {
    CHOICES['task_A review 1 findings'] = ['f-one']
    CHOICES['task_A fix plan 1 notes'] = ['F1 covers f-one']
    CHOICES['task_A fix plan 1 gaps'] = []
    await runOnce()
    eq('ok', (FS[tf('task_A', 1) + '/round-1/fix-plan/output.json'] || {}).ok, true)
    eq('fix brief ran', has('task_A fix 1 F1'), true)
    eq('fix waves saved', !!FS[tf('task_A', 1) + '/round-1/fix-waves/output.json'], true)
    eq('notes on line', fixPlanLineOf(1).notes, ['F1 covers f-one'])
  },
  "a fix plan that names a finding it couldn't cut stops, and its planner line names the finding": async function () {
    CHOICES['task_A review 1 findings'] = ['f-one', 'f-two']
    FIXPLANS['task_A fix plan 1'] = [brief('F1', 1, ['fx1'])]
    CHOICES['task_A fix plan 1 gaps'] = ['f-two: no brief can cut it']
    CHOICES['task_A fix plan 1 notes'] = ['F1 covers f-one']
    var r = await runOnce()
    var o = FS[tf('task_A', 1) + '/round-1/fix-plan/output.json']
    eq('not ok', (o || {}).ok, false)
    eq('problem names the finding', ((o || {}).problem || '').indexOf('f-two: no brief can cut it') >= 0, true)
    var l = fixPlanLineOf(1)
    eq('line names the finding', (l.ended || '').indexOf('f-two: no brief can cut it') >= 0, true)
    eq('line leaves out the note', (l.ended || '').indexOf('F1 covers f-one') < 0, true)
    eq('notes on line', l.notes, ['F1 covers f-one'])
    eq('no fix brief ran', has('task_A fix 1 F1'), false)
    eq('not finished', r.finished, false)
  },
  "a planner's notes go on its run log line": async function () {
    CHOICES['task_A plan notes'] = ['wave 1 covers both scenarios']
    await runOnce()
    eq('notes on line', planLineOf().notes, ['wave 1 covers both scenarios'])
    eq('no notes, empty list', (latestLog('planner').filter(function (l) { return l.task === 'task_B' && l.what === 'plan' })[0] || {}).notes, [])
  },
  'the plan and fix plan prompts tell the planner what goes in notes and what in gaps': async function () {
    CHOICES['task_A review 1 findings'] = ['f-one']
    await runOnce()
    var labels = ['task_A plan', 'task_A fix plan 1']
    labels.forEach(function (L) {
      var p = PROMPTS[L] || ''
      eq(L + ': notes and gaps', p.indexOf("Give what you want the run to know, such as coverage, waves and choices below the bar, as notes. Gaps hold only the findings or acceptance criteria you couldn't cut into a brief") >= 0, true)
      eq(L + ': when a note', p.indexOf('a moved issue, a cached copy, or a change contract (or task) that looks wrong is a note unless it leaves one uncut') >= 0, true)
    })
  },
  'a re-run after the fix plan was saved gives the fix implementer its finding': async function () {
    CHOICES['task_A review 1 findings'] = ['f-one']
    FAIL['task_A fix 1 wave 1 start'] = true
    await runOnce()
    delete FAIL['task_A fix 1 wave 1 start']
    PROMPTS = {}
    CALLS = []
    await runOnce()
    eq('F1 holds its finding', PROMPTS['task_A fix 1 F1'].indexOf('f-one') >= 0, true)
  },
  'a re-run after the fix waves were saved runs them no more': async function () {
    CHOICES['task_A review 1 findings'] = ['f-one']
    FAIL['task_A slow tests 2'] = true
    await runOnce()
    eq('run 1 ran the fix waves', has('task_A fix 1 wave 1 suite'), true)
    delete FAIL['task_A slow tests 2']
    await runOnce()
    eq('fix waves not run again', has('task_A fix 1 wave 1 suite'), false)
    eq('slow step 2 ran', has('task_A slow tests 2'), true)
  },
  'a deferred finding is not cut into a fix brief': async function () {
    CHOICES['task_A review 1 findings'] = ['f-major']
    CHOICES['task_A review 1 deferred'] = ['f-wording']
    await runOnce()
    var fp = PROMPTS['task_A fix plan 1']
    eq('major in plan', fp.indexOf('f-major') >= 0, true)
    eq('wording not in plan', fp.indexOf('f-wording') < 0, true)
    eq('no fix brief holds it', CALLS.filter(function (L) { return / F\d$/.test(L) && PROMPTS[L].indexOf('f-wording') >= 0 }), [])
    eq('saved deferred', FS[tf('task_A', 1) + '/round-1/review/output.json'].deferred, ['f-wording'])
  },
  'a second review with nothing to fix ends the rounds': async function () {
    CHOICES['task_A review 1 findings'] = ['f-one']
    var r = await runOnce()
    eq('no slow 3', has('task_A slow tests 3'), false)
    eq('no review 3', has('task_A review 3'), false)
    eq('rounds saved ok', FS[tf('task_A', 1) + '/rounds/output.json'].ok, true)
    eq('finished', r.finished, true)
  },
  'findings open after the third review block the task': async function () {
    DEPS = { C: ['B'] }
    ;[1, 2, 3].forEach(function (n) { CHOICES['task_B review ' + n + ' findings'] = ['open-' + n] })
    var r = await runOnce()
    eq('no slow 4', has('task_B slow tests 4'), false)
    eq('no review 4', has('task_B review 4'), false)
    eq('no fix plan 3', has('task_B fix plan 3'), false)
    var b = FS[tf('task_B', 2) + '/block/output.json']
    eq('reason', b.reason, 'task_B: findings still open after three review and fix rounds')
    eq('last verdict', b.lastVerdict, 'ok')
    eq('open findings', b.openFindings, ['open-3'])
    eq('blocked with dependent', r.blocked.map(function (x) { return x.task }), ['task_B', 'task_C'])
  },
  'a complete run logs a line for each brief, planning agent, write-tasks stage and task': async function () {
    await runOnce()
    var all = FS[RF + '/run-log.jsonl']
    eq('briefs', latestLog('brief').map(function (l) { return l.task + ' ' + l.id }), ['task_A B1', 'task_A B2', 'task_B B1', 'task_B B2', 'task_C B1', 'task_C B2'])
    eq('planners', latestLog('planner').map(function (l) { return l.task }), ['task_A', 'task_B', 'task_C'])
    eq('usage', runLog('usage').length, 1)
    eq('write-tasks', runLog('write-tasks').length, 1)
    eq('tasks', runLog('task').map(function (l) { return l.task }), ['task_A', 'task_B', 'task_C'])
    eq('every line well formed', all.filter(function (l) { return ['usage', 'review-round', 'review-fixes', 'review-settled'].indexOf(l.kind) < 0 && (!wellFormed(l) || l.run !== 'R') }).length, 0)
    eq('task ended', runLog('task').map(function (l) { return l.ended }), ['finished', 'finished', 'finished'])
  },
  'a brief that hits its turn cap and restarts has a line saying what it did': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    CUT['task_A B1'] = 1
    await runOnce()
    var l = runLog('brief').filter(function (x) { return x.task === 'task_A' }).pop()
    eq('bounds', l.bounds.files, ['f1'])
    eq('commits', l.commits.length > 0, true)
    eq('gate steps', Array.isArray(l.gate) && l.gate.length > 0, true)
    eq('model', l.cost.model, 'sonnet')
    eq('noReport', l.noReport, true)
    eq('restarts', l.restarts, 1)
    eq('agents', l.cost.agents, 2)
    eq('ended', l.ended, 'gate passed')
  },
  'a brief whose implementer and restart end without a report still has a line': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    CUT['task_A B1'] = 0
    CUT['task_A B1 restart'] = 0
    await runOnce()
    var l = runLog('brief').filter(function (x) { return x.task === 'task_A' })[0]
    eq('has a line', !!l, true)
    eq('ended says no report', /no report/.test(l.ended), true)
    eq('noReport', l.noReport, true)
  },
  'a planner line lists the briefs it wrote and its model': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 2, ['f2'])]
    await runOnce()
    var l = runLog('planner').filter(function (x) { return x.task === 'task_A' })[0]
    eq('briefs', l.briefs, ['B1', 'B2'])
    eq('model', l.cost.model, 'opus')
    eq('agents', l.cost.agents, 1)
  },
  'a task line records its review rounds and its deferred findings': async function () {
    CHOICES['task_A review 1 findings'] = ['f-one']
    CHOICES['task_A review 2 deferred'] = ['f-later']
    await runOnce()
    var l = runLog('task').filter(function (x) { return x.task === 'task_A' })[0]
    eq('rounds', l.rounds.length, 2)
    eq('open findings', l.openFindings, ['f-later'])
    eq('blocked', l.blocked, false)
  },
  'a blocked task line says why': async function () {
    ;[1, 2, 3].forEach(function (n) { CHOICES['task_B review ' + n + ' findings'] = ['open-' + n] })
    await runOnce()
    var l = runLog('task').filter(function (x) { return x.task === 'task_B' })[0]
    eq('blocked', l.blocked, true)
    eq('reason', l.reason, 'task_B: findings still open after three review and fix rounds')
    eq('rounds', l.rounds.length, 3)
    eq('open', l.openFindings, ['open-3'])
  },
  'a run that ended opens its list with the scorecard': async function () {
    ;[1, 2, 3].forEach(function (n) { CHOICES['task_B review ' + n + ' findings'] = ['open-' + n] })
    var r = await runOnce()
    var md = FS[RF + '/end-of-run.md']
    eq('returned', r.endOfRun, md)
    eq('title', md.indexOf('# End of run R\n') === 0, true)
    eq('first section', md.match(/^## .*$/m)[0], '## Scorecard')
    eq('first try', md.indexOf('- Passed the gate on the first try: 8 of 8') >= 0, true)
    eq('rounds', md.indexOf('- Review and fix rounds per task: task_A 1, task_B 3, task_C 1') >= 0, true)
    eq('by reason', md.indexOf('- Blocked tasks by reason: findings still open 1\n') >= 0, true)
  },
  'a brief whose gate accepted 3 strays has its plan marked off': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    FILES['task_A B1'] = ['f1', 'h1', 'h2', 'h3']
    await runOnce()
    var md = FS[RF + '/end-of-run.md']
    eq('listed', md.split('## Briefs whose plan was off')[1].indexOf('task_A brief B1: files outside its bounds h1, h2, h3') >= 0, true)
  },
  'a brief whose gate accepted 2 strays is not marked': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    FILES['task_A B1'] = ['f1', 'h1', 'h2']
    await runOnce()
    eq('none', FS[RF + '/end-of-run.md'].split('## Briefs whose plan was off\n\n')[1], 'None.\n')
  },
  'a blocked task is listed with its reason, last verdict and open findings': async function () {
    CHOICES['task_B review 1 findings'] = ['open-1']
    CHOICES['task_B review 2 findings'] = ['open-2']
    CHOICES['task_B review 3 findings'] = ['open-a', 'open-b']
    await runOnce()
    var part = FS[RF + '/end-of-run.md'].split('## Blocked tasks\n\n')[1].split('\n## ')[0]
    eq('task', part.indexOf('- task_B: task_B: findings still open after three review and fix rounds (last review verdict: ok)') >= 0, true)
    eq('findings', part.indexOf('  - open-a\n  - open-b') >= 0, true)
  },
  'a deferred finding is listed under left for the next build': async function () {
    CHOICES['task_A review 1 deferred'] = ['f-wording']
    await runOnce()
    var part = FS[RF + '/end-of-run.md'].split('## Left for the next build\n\n')[1].split('\n## ')[0]
    eq('listed', part.indexOf('task_A (round 1): f-wording') >= 0, true)
  },
  'a run with nothing to report still gives a list': async function () {
    await runOnce()
    var md = FS[RF + '/end-of-run.md']
    eq('first section', md.match(/^## .*$/m)[0], '## Scorecard')
    ;['Decisions by task', 'Blocked tasks', 'Left for the next build', 'Requirements marked unclear', 'Briefs whose plan was off'].forEach(function (n) {
      eq(n, md.split('## ' + n + '\n\n')[1].split('\n')[0], 'None.')
    })
  },
  'decisions are grouped under the task that raised them, with their options, still proposed': async function () {
    DECS['task_A plan'] = ['dec_1']
    DECS['task_B plan'] = ['dec_2']
    DECISIONS.dec_1 = { title: 'first pick', options: ['option a: costs x', 'option b: costs y'] }
    DECISIONS.dec_2 = { title: 'second pick', options: ['option c: costs z'] }
    await runOnce()
    var sec = FS[RF + '/end-of-run.md'].split('## Decisions by task\n\n')[1].split('\n## ')[0]
    eq('grouped', sec, '### task_A\n- dec_1: first pick (proposed)\n  - option a: costs x\n  - option b: costs y\n### task_B\n- dec_2: second pick (proposed)\n  - option c: costs z\n')
  },
  'only the acceptances the run alone made are listed': async function () {
    CONTRACTOF.task_A = 'plan_a'
    SETBY.task_B = 'person'
    await runOnce()
    var sec = FS[RF + '/end-of-run.md'].split('## Accepted only by the run\n\n')[1].split('\n## ')[0]
    eq('listed', sec.split('\n').filter(function (x) { return x }).map(function (x) { return x.split(' ')[1] }), ['task_A', 'task_C', 'plan_a'])
  },
  'a requirement with three decisions against it is marked unclear': async function () {
    DECS['task_A plan'] = ['dec_1', 'dec_2', 'dec_3']
    ;['dec_1', 'dec_2', 'dec_3'].forEach(function (d) { DECISIONS[d] = { against: ['req_1'] } })
    await runOnce()
    var md = FS[RF + '/end-of-run.md']
    eq('marked', md.split('## Requirements marked unclear\n\n')[1].split('\n')[0], '- req_1: 3 decisions against it')
    eq('scorecard decisions', md.indexOf('- Decisions recorded: 3') >= 0, true)
    eq('scorecard unclear', md.indexOf('- Requirements marked unclear: 1') >= 0, true)
  },
  'a requirement with two decisions against it is not marked': async function () {
    DECS['task_A plan'] = ['dec_1', 'dec_2']
    ;['dec_1', 'dec_2'].forEach(function (d) { DECISIONS[d] = { against: ['req_1'] } })
    await runOnce()
    var md = FS[RF + '/end-of-run.md']
    eq('not marked', md.split('## Requirements marked unclear\n\n')[1].split('\n')[0], 'None.')
    eq('scorecard unclear', md.indexOf('- Requirements marked unclear: 0') >= 0, true)
  },
  'a requirement that one decision contradicts is marked unclear': async function () {
    REQS.req_2 = true
    CONTRA['task_A B1'] = ['req_2']
    await runOnce()
    var md = FS[RF + '/end-of-run.md']
    eq('marked', md.split('## Requirements marked unclear\n\n')[1].split('\n')[0], '- req_2: 0 decisions against it, contradicted by a decision')
  },
  'the scorecard line is added to the efficiency notes, once per run, keeping earlier lines': async function () {
    ARGS.efficiencyNotes = '/ws/notes.md'
    FS['/ws/notes.md'] = ['2026-01-01 OLD briefs 1; first try 1 of 1']
    await runOnce()
    eq('two lines', FS['/ws/notes.md'].length, 2)
    eq('earlier line kept', FS['/ws/notes.md'][0], '2026-01-01 OLD briefs 1; first try 1 of 1')
    eq('starts with date and run', /^\d{4}-\d\d-\d\d R briefs /.test(FS['/ws/notes.md'][1]), true)
    await runOnce()
    eq('still two lines', FS['/ws/notes.md'].length, 2)
    delete ARGS.efficiencyNotes
  },
  'an unfinished run adds no efficiency notes line; the run that finishes adds one': async function () {
    ARGS.efficiencyNotes = '/ws/notes.md'
    FAIL['task_B wave 2 commits'] = true
    var r = await runOnce()
    eq('run 1 unfinished', r.finished, false)
    eq('none while unfinished', (FS['/ws/notes.md'] || []).length, 0)
    delete FAIL['task_B wave 2 commits']
    r = await runOnce()
    eq('finished', r.finished, true)
    eq('one line', FS['/ws/notes.md'].length, 1)
    await runOnce()
    eq('still one line', FS['/ws/notes.md'].length, 1)
    delete ARGS.efficiencyNotes
  },
  'no efficiency notes line when the run names none': async function () {
    await runOnce()
    eq('none', Object.keys(FS).filter(function (k) { return k.indexOf('notes') >= 0 }).length, 0)
  },
  'the end-of-run list says what it cannot measure': async function () {
    await runOnce()
    eq('known limits', FS[RF + '/end-of-run.md'].indexOf('## Known limits') >= 0, true)
  },
  'a brief that hits the turn cap is flagged on its log line': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1'])]
    CUT['task_A B1'] = 1
    await runOnce()
    eq('flag', runLog('brief').some(function (l) { return l.hitCap === true }), true)
  },
  'a re-run keeps the decisions and the earlier lines of a stopped task': async function () {
    DECS['task_A plan'] = ['dec_1']
    FAIL['task_B wave 2 commits'] = true
    await runOnce()
    delete FAIL['task_B wave 2 commits']
    DECS['task_A plan'] = []
    await runOnce()
    var md = FS[RF + '/end-of-run.md']
    eq('decision kept', md.indexOf('- dec_1') >= 0, true)
  },
  'a re-run adds no task line for a task that stays blocked': async function () {
    CONTRA['plan task_B'] = ['dec_x']
    await runOnce()
    var n = runLog('task').filter(function (x) { return x.task === 'task_B' }).length
    eq('blocked task logged', n, 1)
    await runOnce()
    eq('same count', runLog('task').filter(function (x) { return x.task === 'task_B' }).length, n)
    eq('still listed as blocked', FS[RF + '/end-of-run.md'].indexOf('task_B') >= 0, true)
  },
  'lines are saved before the run ends': async function () {
    var seen = -1
    var lg = function (m) { if (/task_B/.test(m) && seen < 0) seen = (FS[RF + '/run-log.jsonl'] || []).length }
    await main(ARGS, agent, lg)
    eq('lines already saved', seen > 0, true)
  },
  'a finished run run twice keeps its end-of-run list': async function () {
    DECS['task_A plan'] = ['dec_1']
    await runOnce()
    var md = FS[RF + '/end-of-run.md']
    await runOnce()
    eq('list kept', FS[RF + '/end-of-run.md'].indexOf('- dec_1') >= 0, true)
    eq('scorecard kept', FS[RF + '/end-of-run.md'].indexOf('- Decisions recorded: 1') >= 0, true)
  },
  'blocked tasks are counted by their typed class': async function () {
    FAIL['task_B wave 2 commits'] = true
    await runOnce()
    var md = FS[RF + '/end-of-run.md']
    var sec = md.split('Blocked')[1] || ''
    eq('has a count', /\d/.test(sec), true)
    eq('typed', runLog('task').filter(function (l) { return l.blocked }).every(function (l) { return typeof l.class === 'string' && l.class !== '' }), true)
  },
  'a decision names a requirement only through its bears_on links': async function () {
    DECS['task_A plan'] = ['dec_1', 'dec_2', 'dec_3']
    ;['dec_1', 'dec_2', 'dec_3'].forEach(function (d) { DECISIONS[d] = { against: [] } })
    await runOnce()
    eq('none marked', FS[RF + '/end-of-run.md'].split('## Requirements marked unclear\n\n')[1].split('\n')[0], 'None.')
    eq('prompt asks for bears_on', PROMPTS['read decisions'].indexOf('bears_on') >= 0, true)
  },
  'a re-run appends its lines and keeps the first pass lines': async function () {
    FAIL['task_B wave 2 commits'] = true
    await runOnce()
    var first = JSON.stringify(FS[RF + '/run-log.jsonl'])
    var n = FS[RF + '/run-log.jsonl'].length
    delete FAIL['task_B wave 2 commits']
    await runOnce()
    var after = FS[RF + '/run-log.jsonl']
    eq('first pass kept', JSON.stringify(after.slice(0, n)), first)
    eq('more lines', after.length > n, true)
    eq('finished task not logged again', runLog('task').filter(function (x) { return x.task === 'task_A' }).length, 1)
  },
  'a flush only appends; the log is read back before each review brief and once for the end-of-run list': async function () {
    await runOnce()
    eq('flushes ask for no read-back', PROMPTS['save run log'].indexOf('jq') < 0, true)
    eq('read once', CALLS.filter(function (c) { return c === 'read run log' }).length, 4)
    eq('list made from the file', md().indexOf('## Scorecard') >= 0, true)
  },
  'an implementer decision is in the log once its brief is saved': async function () {
    DECS['task_A B1'] = ['dec_i']
    await stoppedAt('task_A review brief 1')
    eq('logged before the stop', runLog('brief').some(function (l) { return l.task === 'task_A' && (l.decisions || []).indexOf('dec_i') >= 0 }), true)
    await runOnce()
    eq('listed after the re-run', part('Decisions by task').indexOf('dec_i') >= 0, true)
  },
  'a wave 1 brief line is saved before wave 2 runs': async function () {
    PLANS.task_A = [brief('B1', 1, ['f1']), brief('B2', 2, ['f2'])]
    await stoppedAt('task_A B2')
    eq('B1 logged', runLog('brief').some(function (l) { return l.task === 'task_A' && l.id === 'B1' }), true)
  },
  'a contract drafter decision is in the log once the drafter returns': async function () {
    withDraft('task_A')
    CONTRACT['task_A contract review 1'] = { ok: true, problem: '', verdict: 'ready', report: 'Verdict: ready', block: '', blockDetail: '' }
    CONTRACT['task_A draft contract'].decisions = ['dec_c']
    await stoppedAt('task_A plan setup')
    eq('logged before the stop', runLog('contract-drafter').some(function (l) { return l.task === 'task_A' && l.decisions.indexOf('dec_c') >= 0 }), true)
    await runOnce()
    eq('listed after the re-run', part('Decisions by task').indexOf('dec_c') >= 0, true)
  },
  'the write-tasks line is saved before the symbol table': async function () {
    DECS['draft A'] = ['dec_w']
    await stoppedAt('save symbols')
    eq('logged before the stop', runLog('write-tasks').length, 1)
    await runOnce()
    eq('not logged again', runLog('write-tasks').length, 1)
    eq('listed', part('Decisions by task').indexOf('dec_w') >= 0, true)
  },
  'a re-run logs the write-tasks line the host stop lost, with its decisions': async function () {
    DECS['draft A'] = ['dec_w']
    await stoppedWhen(function (p, o) { return o.label === 'save run log' && p.indexOf('"kind":"write-tasks"') >= 0 })
    eq('tasks saved', !!FS[RF + '/write-tasks/tasks.json'], true)
    eq('no line yet', runLog('write-tasks').length, 0)
    await runOnce()
    eq('logged once', runLog('write-tasks').length, 1)
    eq('listed', part('Decisions by task').indexOf('dec_w') >= 0, true)
  },
  'the scorecard counts blocked tasks by the class of their block': async function () {
    REVIEWS.task_B = [{ verdict: 'needs changes', findings: ['f'], block: 'trace', blockDetail: 'scenario 2' }]
    await runOnce()
    eq('by reason', part('Scorecard').indexOf('Blocked tasks by reason: trace 1') >= 0, true)
  },
  'a blocked class survives a re-run': async function () {
    REVIEWS.task_B = [{ verdict: 'needs changes', findings: ['f'], block: 'trace', blockDetail: 'scenario 2' }]
    await stoppedAt('task_A review brief 1')
    await runOnce()
    eq('by reason', part('Scorecard').indexOf('Blocked tasks by reason: trace 1') >= 0, true)
  },
  'a re-run reads the contract and the block class back from the run folder': async function () {
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [{ id: 'B1', wave: 0, title: 't', brief: 'do 1', model: 'sonnet', test: 'go test ./x', bounds: { symbols: [{ name: 'Foo', op: 'add' }], helperFiles: [], packages: [], files: ['x/a.go'] } }]
    await stoppedAt('task_A review brief 1')
    var r = await runOnce()
    eq('contract accepted by the run', part('Accepted only by the run').indexOf('plan_a') >= 0, true)
    eq('resume asked for both', PROMPTS['resume state'].indexOf('.setup.contract') >= 0 && PROMPTS['resume state'].indexOf('openFindings, class}') >= 0, true)
  },
}

// task_A has the change contract plan_a, and its wave 1 brief B2 reports 'contract wrong', which the planner finds no re-cut can fit. The revision starts from the accepted plan_a, its drafter returns it, its first review is ready, and the re-plan gives B2 again.
function sendBack() {
  CONTRACTOF.task_A = 'plan_a'
  PLANS.task_A = [brief('B1', 0, ['t1']), brief('B2', 1, ['f2'])]
  CWRONG['task_A B2'] = 'Foo takes a context'
  MISFIT['task_A B2 misfit recut'] = { ok: true, problem: '', action: 'revise', reason: 'the contract gives Foo no context' }
  CONTRACT['task_A revision contract state'] = { ok: true, problem: '', state: 'ready', plan: 'plan_a', priorRounds: 0, lastReport: '' }
  CONTRACT['task_A revise contract after report'] = { ok: true, problem: '', noSymbols: false, plan: 'plan_a', decisions: [], contradicts: [] }
  CONTRACT['task_A revision contract review 1'] = { ok: true, problem: '', verdict: 'ready', report: 'Verdict: ready', block: '', blockDetail: '' }
  HOOKS['task_A revision plan'] = function () { PLANS.task_A = [Object.assign(brief('B2', 1, ['f2']), { brief: 'do B2 to the revision' })] }
}

var REVISION_TESTS = {
  'the reviewer can tell a sent-back brief\'s row from its rebuild against the revised contract': async function () {
    sendBack()
    FILES['task_A B2'] = ['f2', 'h9']
    await runOnce()
    var rows = (PROMPTS['task_A review 1'] || '').split('\n').filter(function (l) { return l.indexOf('- brief B2 (') === 0 })
    eq('two rows', rows.length, 2)
    eq('sent back', rows.filter(function (r) { return r.indexOf('; ended: contract wrong') >= 0 && r.indexOf('change contract revision') < 0 }).length, 1)
    eq('rebuilt', rows.filter(function (r) { return r.indexOf('- brief B2 (waves, change contract revision; commits ') === 0 }).length, 1)
  },
  'an empty revision re-plan stops the task': async function () {
    sendBack()
    HOOKS['task_A revision plan'] = function () { PLANS.task_A = [] }
    var r = await runOnce()
    eq('no re-planned brief built', CALLS.some(function (c) { return /^task_A revision B\d/.test(c) }), false)
    eq('plan not ok', latestLog('planner').filter(function (l) { return l.what === 'revision plan' }).map(function (l) { return l.ended !== 'ok' }), [true])
    eq('not finished', r.finished, false)
  },
  'a revision re-plan that leaves out an unbuilt brief stops the task': async function () {
    sendBack()
    PLANS.task_A = [brief('B1', 0, ['t1']), brief('B2', 1, ['f2']), brief('B3', 2, ['f3'])]
    var r = await runOnce()
    eq('B2 not built', has('task_A revision B2'), false)
    eq('names B3', latestLog('planner').filter(function (l) { return l.what === 'revision plan' }).map(function (l) { return l.ended.indexOf('B3') >= 0 }), [true])
    eq('not finished', r.finished, false)
  },
  'a revision re-plan with two wave 0 briefs stops the task': async function () {
    sendBack()
    HOOKS['task_A revision plan'] = function () { PLANS.task_A = [brief('B4', 0, ['t4']), brief('B5', 0, ['t5']), brief('B2', 1, ['f2'])] }
    var r = await runOnce()
    eq('wave 0 briefs not built', has('task_A revision B4') || has('task_A revision B5'), false)
    eq('names wave 0', latestLog('planner').filter(function (l) { return l.what === 'revision plan' }).map(function (l) { return l.ended.indexOf('wave 0') >= 0 }), [true])
    eq('not finished', r.finished, false)
  },
  'a contract wrong report no re-cut can fit sends the change contract back to its drafter with the report': async function () {
    sendBack()
    var r = await runOnce()
    eq('sent back once', runLog('contract-sent-back').map(function (l) { return [l.task, l.round, l.id, l.plan, l.report, l.why] }), [['task_A', 0, 'B2', 'plan_a', 'Foo takes a context', 'the contract gives Foo no context']])
    var reopen = CALLS.indexOf('task_A reopen contract after report')
    eq('reopened before the drafter', reopen >= 0 && reopen < CALLS.indexOf('task_A revise contract after report'), true)
    eq('set back to proposed', PROMPTS['task_A reopen contract after report'].indexOf('mason status proposed --by run:R plan_a') >= 0, true)
    eq('drafter in revise mode', PROMPTS['task_A revise contract after report'].indexOf('Draft a change contract in mode revise plan_a.') >= 0, true)
    eq('drafter given the report', PROMPTS['task_A revise contract after report'].indexOf("its 'contract wrong' report: Foo takes a context") >= 0, true)
    eq('drafter agent', OPTS['task_A revise contract after report'].agentType, 'foreman:change-contract-drafter')
    eq('saved', FS[tf('task_A', 1) + '/contract-wrong/output.json'].actions, ['revise'])
    eq('not blocked as contract broken', latestLog('task').filter(function (l) { return l.task === 'task_A' }).map(function (l) { return l.class }), [''])
    eq('no block', r.blocked, [])
  },
  'a fix brief\'s contract wrong report no re-cut can fit sends the change contract back, and the round builds the re-planned briefs': async function () {
    sendBack()
    delete CWRONG['task_A B2']
    CHOICES['task_A review 1 findings'] = ['Foo leaks']
    CWRONG['task_A fix 1 F1'] = 'Foo takes a context'
    MISFIT['task_A fix 1 F1 misfit recut'] = { ok: true, problem: '', action: 'revise', reason: 'the contract gives Foo no context' }
    HOOKS['task_A revision plan'] = function () { PLANS.task_A = [brief('F1', 1, ['fx1'])] }
    var r = await runOnce()
    eq('sent back from the round', runLog('contract-sent-back').map(function (l) { return [l.id, l.round] }), [['F1', 1]])
    eq('re-planned fix brief built', has('task_A revision F1'), true)
    eq('no block', r.blocked, [])
  },
  'a sent-back change contract has its examples built before each review round and is accepted by the run': async function () {
    sendBack()
    CONTRACT['task_A revision contract review 1'] = { ok: true, problem: '', verdict: 'needs changes', report: 'Verdict: needs changes', block: '', blockDetail: '' }
    CONTRACT['task_A revision contract review 2'] = { ok: true, problem: '', verdict: 'ready', report: 'Verdict: ready', block: '', blockDetail: '' }
    SETBY.plan_a = 'act_person'
    HOOKS['task_A revision accept contract'] = function () { delete SETBY.plan_a }
    await runOnce()
    eq('rounds logged', runLog('contract-round').map(function (l) { return [l.task, l.what, l.examplesBuilt, l.verdict] }), [['task_A', 'revision round 1', true, 'needs changes'], ['task_A', 'revision round 2', true, 'ready']])
    eq('examples built before each review', [1, 2].every(function (n) { var c = CALLS.indexOf('task_A revision pre-round check ' + n); return c >= 0 && c < CALLS.indexOf('task_A revision contract review ' + n) }), true)
    eq('accepted by the run', has('task_A revision accept contract'), true)
    eq('listed', part('Accepted only by the run').indexOf('plan_a') >= 0, true)
  },
  'after the revision passes, the planner re-plans the affected briefs and they are built against it': async function () {
    sendBack()
    var r = await runOnce()
    var accept = CALLS.indexOf('task_A revision accept contract')
    eq('re-planned after acceptance', accept >= 0 && CALLS.indexOf('task_A revision plan') > accept, true)
    eq('planner agent', OPTS['task_A revision plan'].agentType, 'foreman:planner')
    eq('re-plan prompt names the revision', PROMPTS['task_A revision plan'].indexOf('Re-plan task task_A against its revised change contract plan_a') >= 0, true)
    eq('re-plan prompt gives the report', PROMPTS['task_A revision plan'].indexOf('The report: Foo takes a context') >= 0, true)
    eq('planner line', latestLog('planner').filter(function (l) { return l.what === 'revision plan' }).map(function (l) { return l.briefs }), [['B2']])
    eq('built against the revision', latestLog('brief').filter(function (l) { return l.revision }).map(function (l) { return [l.id, l.ended] }), [['B2', 'gate passed']])
    eq('first-pass lines not marked as revision', latestLog('brief').filter(function (l) { return !l.revision }).every(function (l) { return l.what === undefined }), true)
    eq('not blocked', part('Blocked tasks'), 'None.')
    eq('finished', r.finished, true)
  },
  'no re-planned brief is built before the revision passes its review': async function () {
    sendBack()
    delete CONTRACT['task_A revision contract review 1']
    await stoppedAt('task_A revision contract review 2')
    eq('not re-planned', has('task_A revision plan'), false)
    eq('no re-planned brief built', CALLS.some(function (c) { return /^task_A revision B\d/.test(c) }), false)
    eq('no re-planned brief logged', runLog('brief').filter(function (l) { return l.revision }), [])
  },
  'a re-planned brief whose report used no restart takes its restart when it fails its gate': async function () {
    sendBack()
    GATE['task_A revision B2 gate test'] = [
      { ok: true, problem: '', passed: false, failures: [{ files: ['f2'], text: 'TestFoo fails' }] },
      { ok: true, problem: '', passed: true, failures: [], changed: [] }
    ]
    var r = await runOnce()
    eq('the report used no restart', has('task_A B2 restart'), false)
    eq('restart taken', has('task_A revision B2 restart'), true)
    eq('logged', latestLog('brief').filter(function (l) { return l.revision }).map(function (l) { return [l.id, l.restarts, l.recuts, l.ended] }), [['B2', 1, 0, 'gate passed']])
    eq('no block', r.blocked, [])
  },
  'a revision whose examples still don\'t build after the third round blocks the task': async function () {
    sendBack()
    delete CONTRACT['task_A revision contract review 1']
    ;[1, 2, 3].forEach(function (n) { CONTRACT['task_A revision pre-round check ' + n] = { ok: true, problem: '', passed: false, report: 'x/a.go:3: undefined: Ctx' } })
    var r = await runOnce()
    var a = r.blocked.find(function (b) { return b.task === 'task_A' })
    eq('reason', a && a.reason, "plan_a and task_A: the change contract's examples don't build")
    eq('class', a && a.class, 'examples do not build')
    eq('listed', part('Blocked tasks').indexOf("- task_A: plan_a and task_A: the change contract's examples don't build") >= 0, true)
    eq('not re-planned', has('task_A revision plan'), false)
  },
  'a revision whose review hasn\'t settled after the third round blocks the task': async function () {
    sendBack()
    delete CONTRACT['task_A revision contract review 1']
    var r = await runOnce()
    var a = r.blocked.find(function (b) { return b.task === 'task_A' })
    eq('reason', a && a.reason, "plan_a and task_A: review didn't settle the change contract after the third round")
    eq('class', a && a.class, 'review not settled')
    eq('listed', part('Blocked tasks').indexOf("- task_A: plan_a and task_A: review didn't settle the change contract after the third round") >= 0, true)
    eq('not re-planned', has('task_A revision plan'), false)
  },
  'a drafter that fails on the sent-back contract blocks the task, naming its failure': async function () {
    sendBack()
    FAIL['task_A revise contract after report'] = true
    var r = await runOnce()
    var a = r.blocked.find(function (b) { return b.task === 'task_A' })
    eq('reason', a && a.reason, "task_A: the change contract's revision failed: the drafter failed: failed: task_A revise contract after report")
    eq('listed', part('Blocked tasks').indexOf("- task_A: task_A: the change contract's revision failed: the drafter failed") >= 0, true)
    eq('not re-planned', has('task_A revision plan'), false)
  },
  'a drafter that returns no revision blocks the task': async function () {
    sendBack()
    CONTRACT['task_A revise contract after report'] = { ok: true, problem: '', noSymbols: true, plan: '', decisions: [], contradicts: [] }
    var r = await runOnce()
    var a = r.blocked.find(function (b) { return b.task === 'task_A' })
    eq('reason', a && a.reason, "task_A: the change contract's revision failed: the drafter returned no revision")
    eq('not re-planned', has('task_A revision plan'), false)
  },
  'a revision that picks above the bar is recorded as a proposed decision and built on': async function () {
    sendBack()
    CONTRACT['task_A revise contract after report'] = { ok: true, problem: '', noSymbols: false, plan: 'plan_a', decisions: ['dec_r1'], contradicts: [] }
    DECISIONS.dec_r1 = { title: 'Foo takes a context', options: ['take a context: a signature change (the pick)', 'keep Foo: a wrapper'] }
    var r = await runOnce()
    var d = part('Decisions by task')
    eq('decision listed', d.indexOf('- dec_r1: Foo takes a context (proposed)') >= 0, true)
    eq('options listed', d.indexOf('  - take a context: a signature change (the pick)') >= 0 && d.indexOf('  - keep Foo: a wrapper') >= 0, true)
    eq('built', latestLog('brief').some(function (l) { return l.revision && l.id === 'B2' && l.ended === 'gate passed' }), true)
    eq('no block', r.blocked, [])
  },
  'a revision whose pick contradicts an accepted record blocks the task, naming it': async function () {
    sendBack()
    CONTRACT['task_A revise contract after report'] = { ok: true, problem: '', noSymbols: false, plan: 'plan_a', decisions: [], contradicts: ['dec_acc'] }
    var r = await runOnce()
    var a = r.blocked.find(function (b) { return b.task === 'task_A' })
    eq('reason', a && a.reason, "task_A: the change contract's pick contradicts dec_acc")
    eq('class', a && a.class, 'contradicts')
    eq('listed', part('Blocked tasks').indexOf("- task_A: task_A: the change contract's pick contradicts dec_acc") >= 0, true)
    eq('not re-planned', has('task_A revision plan'), false)
  },
  'a second contract wrong report after the revision blocks the task as contract broken': async function () {
    sendBack()
    CWRONG['task_A revision B2'] = 'Foo takes two contexts'
    var r = await runOnce()
    var a = r.blocked.find(function (b) { return b.task === 'task_A' })
    eq('reason', a && a.reason, "task_A: contract broken: a second 'contract wrong' report, from brief B2: Foo takes two contexts")
    eq('listed', part('Blocked tasks').indexOf("- task_A: task_A: contract broken: a second 'contract wrong' report, from brief B2: Foo takes two contexts") >= 0, true)
    eq('sent back once', runLog('contract-sent-back').length, 1)
    eq('drafted once', CALLS.filter(function (c) { return c === 'task_A revise contract after report' }).length, 1)
  },
  'a second contract wrong report after a re-cut doesn\'t send the change contract back': async function () {
    CONTRACTOF.task_A = 'plan_a'
    PLANS.task_A = [brief('B1', 0, ['t1']), brief('B2', 1, ['f2'])]
    CWRONG['task_A B2'] = 'Foo takes a context'
    CWRONG['task_A B2 recut implement'] = 'Foo still takes a context'
    var r = await runOnce()
    var a = r.blocked.find(function (b) { return b.task === 'task_A' })
    eq('class', a && a.class, 'contract broken')
    eq('listed', part('Blocked tasks').indexOf("- task_A: task_A: contract broken: a second 'contract wrong' report, from brief B2") >= 0, true)
    eq('not sent back', runLog('contract-sent-back'), [])
    eq('no drafter', has('task_A revise contract after report'), false)
  },
  'a planner that fails on a contract wrong report doesn\'t send the change contract back': async function () {
    sendBack()
    FAIL['task_A B2 misfit recut'] = true
    var r = await runOnce()
    var a = r.blocked.find(function (b) { return b.task === 'task_A' })
    eq('reason', a && a.reason, "task_A: contract broken: brief B2 reported 'contract wrong' (Foo takes a context); the planner could not re-cut it: the planner failed: failed: task_A B2 misfit recut")
    eq('class', a && a.class, 'contract broken')
    eq('not sent back', runLog('contract-sent-back'), [])
    eq('no drafter', has('task_A revise contract after report'), false)
  },
  'a planner that gives neither a usable re-cut nor a finding that none can fit doesn\'t send the change contract back': async function () {
    sendBack()
    MISFIT['task_A B2 misfit recut'] = { ok: true, problem: '', action: 'recut', reason: 'unsure' }
    var r = await runOnce()
    var a = r.blocked.find(function (b) { return b.task === 'task_A' })
    eq('reason', a && a.reason, "task_A: contract broken: brief B2 reported 'contract wrong' (Foo takes a context); the planner could not re-cut it: unsure")
    eq('not sent back', runLog('contract-sent-back'), [])
    eq('no drafter', has('task_A revise contract after report'), false)
  },
  'a run stopped during the revision carries it on, with one revision': async function () {
    sendBack()
    await stoppedAt('task_A revision contract review brief 1')
    eq('saved as drafted', FS[tf('task_A', 1) + '/contract-wrong/output.json'].revision.state, 'drafted')
    CONTRACT['task_A revision contract state'] = { ok: true, problem: '', state: 'proposed', plan: 'plan_a', priorRounds: 0, lastReport: '' }
    var r = await runOnce()
    eq('resume asks for the revision', PROMPTS['resume state'].indexOf('revision/waves/briefs/') >= 0, true)
    eq('planner not asked again', has('task_A B2 misfit recut'), false)
    eq('not reopened again', has('task_A reopen contract after report'), false)
    eq('not drafted again', has('task_A revise contract after report'), false)
    eq('re-draft not recorded again', has('task_A revision record re-draft'), false)
    eq('revision carried on', has('task_A revision contract review 1'), true)
    eq('re-planned once it passes', CALLS.indexOf('task_A revision plan') > CALLS.indexOf('task_A revision accept contract'), true)
    eq('re-planned brief built', has('task_A revision B2'), true)
    eq('re-planned brief given its revised text', PROMPTS['task_A revision B2'].indexOf('do B2 to the revision') >= 0, true)
    eq('one revision', runLog('contract-sent-back').length, 1)
    eq('not blocked', part('Blocked tasks'), 'None.')
    eq('no block', r.blocked, [])
  },
  'a run stopped after the sent-back revision is drafted records its re-draft once and drafts it once': async function () {
    sendBack()
    await stoppedAt('task_A revision record re-draft')
    var saved = FS[tf('task_A', 1) + '/contract-wrong/output.json'].revision
    eq('saved as drafted', [saved.state, !!saved.redrafted], ['drafted', false])
    CONTRACT['task_A revision contract state'] = { ok: true, problem: '', state: 'proposed', plan: 'plan_a', priorRounds: 0, lastReport: '' }
    var r = await runOnce()
    eq('not drafted again', has('task_A revise contract after report'), false)
    eq('not reopened again', has('task_A reopen contract after report'), false)
    eq('re-draft recorded once', CALLS.filter(function (c) { return c === 'task_A revision record re-draft' }).length, 1)
    eq('one revision', runLog('contract-sent-back').length, 1)
    eq('re-planned brief built', has('task_A revision B2'), true)
    eq('no block', r.blocked, [])
  },
  'a drafter that returns a different plan for the sent-back contract blocks the task': async function () {
    sendBack()
    CONTRACT['task_A revise contract after report'] = { ok: true, problem: '', noSymbols: false, plan: 'plan_b', decisions: [], contradicts: [] }
    var r = await runOnce()
    var a = r.blocked.find(function (b) { return b.task === 'task_A' })
    eq('reason', a && a.reason, "task_A: the change contract's revision failed: the drafter returned plan_b, not plan_a")
    eq('no re-draft record', has('task_A revision record re-draft'), false)
    eq('not accepted', has('task_A revision accept contract'), false)
    eq('not re-planned', has('task_A revision plan'), false)
    eq('no re-planned brief built', has('task_A revision B2'), false)
  },
  'a run stopped with the revision sent carries it on, with one revision': async function () {
    sendBack()
    await stoppedAt('task_A revise contract after report')
    eq('saved as sent', FS[tf('task_A', 1) + '/contract-wrong/output.json'].revision.state, 'sent')
    CONTRACT['task_A revision contract state'] = { ok: true, problem: '', state: 'proposed', plan: 'plan_a', priorRounds: 0, lastReport: '' }
    var r = await runOnce()
    eq('one revision', runLog('contract-sent-back').length, 1)
    eq('re-planned brief built', has('task_A revision B2'), true)
    eq('built against the revision', latestLog('brief').filter(function (l) { return l.revision }).map(function (l) { return [l.id, l.ended] }), [['B2', 'gate passed']])
    eq('not blocked', part('Blocked tasks'), 'None.')
    eq('no block', r.blocked, [])
  },
  'a run stopped with the revision accepted carries it on, with one revision': async function () {
    sendBack()
    await stoppedAt('task_A revision plan')
    eq('saved as accepted', FS[tf('task_A', 1) + '/contract-wrong/output.json'].revision.state, 'accepted')
    var r = await runOnce()
    eq('one revision', runLog('contract-sent-back').length, 1)
    eq('re-planned brief built', has('task_A revision B2'), true)
    eq('built against the revision', latestLog('brief').filter(function (l) { return l.revision }).map(function (l) { return [l.id, l.ended] }), [['B2', 'gate passed']])
    eq('not blocked', part('Blocked tasks'), 'None.')
    eq('no block', r.blocked, [])
    eq('not reviewed again', has('task_A revision contract review 1'), false)
  },
  'a run stopped with the revision replanned carries it on, with one revision': async function () {
    sendBack()
    await stoppedAt('task_A revision B2')
    eq('saved as replanned', FS[tf('task_A', 1) + '/contract-wrong/output.json'].revision.state, 'replanned')
    var r = await runOnce()
    eq('one revision', runLog('contract-sent-back').length, 1)
    eq('re-planned brief built', has('task_A revision B2'), true)
    eq('built against the revision', latestLog('brief').filter(function (l) { return l.revision }).map(function (l) { return [l.id, l.ended] }), [['B2', 'gate passed']])
    eq('not blocked', part('Blocked tasks'), 'None.')
    eq('no block', r.blocked, [])
    eq('not re-planned again', has('task_A revision plan'), false)
  },
  'two contract wrong reports in one wave send the change contract back once and don\'t block the task': async function () {
    sendBack()
    PLANS.task_A = [brief('B1', 0, ['t1']), brief('B2', 1, ['f2']), brief('B3', 1, ['f3'])]
    CWRONG['task_A B3'] = 'Foo takes a context'
    HOOKS['task_A revision plan'] = function () { PLANS.task_A = [brief('B2', 1, ['f2']), brief('B3', 1, ['f3'])] }
    var r = await runOnce()
    eq('sent back by B2', runLog('contract-sent-back').map(function (l) { return l.id }), ['B2'])
    eq('B3 not re-cut', has('task_A B3 misfit recut'), false)
    eq('drafter ran', has('task_A revise contract after report'), true)
    var cw = FS[tf('task_A', 1) + '/contract-wrong/output.json']
    eq('counted once', [cw.count, cw.actions], [1, ['revise']])
    var p = PROMPTS['task_A revision plan']
    eq('B3 not built', p.indexOf('- B3 (wave 1): ') >= 0 && p.indexOf('- B3 (wave 1, built)') < 0, true)
    eq('B3 built against the revision', has('task_A revision B3'), true)
    eq('no block', r.blocked, [])
    eq('finished', r.finished, true)
  },
  'a pick in the wave that sends the change contract back blocks the task, naming what it contradicts': async function () {
    sendBack()
    PLANS.task_A = [brief('B1', 0, ['t1']), brief('B2', 1, ['f2']), brief('B3', 1, ['f3'])]
    CONTRA['task_A B3'] = ['dec_acc']
    HOOKS['task_A revision plan'] = function () { PLANS.task_A = [brief('B2', 1, ['f2'])] }
    var r = await runOnce()
    var a = r.blocked.find(function (b) { return b.task === 'task_A' })
    eq('reason', a && a.reason, "task_A: the run's pick contradicts dec_acc")
    eq('class', a && a.class, 'contradicts')
    eq('listed', part('Blocked tasks').indexOf("- task_A: task_A: the run's pick contradicts dec_acc") >= 0, true)
    eq('not reopened', has('task_A reopen contract after report'), false)
    eq('not drafted', has('task_A revise contract after report'), false)
    eq('not built against a revision', has('task_A revision B2'), false)
    var r2 = await runOnce()
    var a2 = r2.blocked.find(function (b) { return b.task === 'task_A' })
    eq('still blocked', a2 && a2.reason, "task_A: the run's pick contradicts dec_acc")
    eq('not drafted on the re-run', has('task_A revise contract after report'), false)
  },
  'a brief whose regate is pending when the change contract is sent back counts as not built': async function () {
    regatePendingSendBack()
    var r = await runOnce()
    eq('no regate', has('task_A B3 regate checkout'), false)
    var p = PROMPTS['task_A revision plan']
    eq('B3 not built', p.indexOf('- B3 (wave 1): ') >= 0 && p.indexOf('- B3 (wave 1, built)') < 0, true)
    eq('logged', latestLog('brief').filter(function (l) { return !l.revision && l.id === 'B3' }).map(function (l) { return l.ended }), ['not built: the change contract was sent back before its regate'])
    eq('saved', FS[tf('task_A', 1) + '/waves/briefs/B3/output.json'].gatePassed, false)
    eq('B3 built against the revision', has('task_A revision B3'), true)
    eq('no block', r.blocked, [])
  },
  'a run started again after a send-back counts a regate-pending brief as not built': async function () {
    regatePendingSendBack()
    await stoppedAt('task_A revision plan')
    await runOnce()
    var p = PROMPTS['task_A revision plan']
    eq('B3 not built', p.indexOf('- B3 (wave 1): ') >= 0 && p.indexOf('- B3 (wave 1, built)') < 0, true)
    eq('B3 built against the revision', has('task_A revision B3'), true)
  },
}

// as sendBack, with a brief B3 before B2 whose failure on B2's file leaves its regate pending
function regatePendingSendBack() {
  sendBack()
  PLANS.task_A = [brief('B1', 0, ['t1']), brief('B3', 1, ['f3']), brief('B2', 1, ['f2'])]
  GATE['task_A B3 gate test'] = { ok: true, problem: '', passed: false, failures: [{ files: ['f2'], text: 'TestBar fails' }] }
  HOOKS['task_A revision plan'] = function () { PLANS.task_A = [brief('B3', 1, ['f3']), brief('B2', 1, ['f2'])] }
}

function md() { return FS[RF + '/end-of-run.md'] || '' }
function part(name) { var s = md().split('## ' + name + '\n\n')[1]; return s ? s.split('\n## ')[0].trim() : '' }
// runs main with an agent that never returns at label: the host stopped the run there
async function stoppedAt(label) {
  var hit
  var reached = new Promise(function (res) { hit = res })
  var ag = function (p, o) { if (o.label === label) { hit(); return new Promise(function () {}) } return agent(p, o) }
  CALLS = []; REVIEWED = {}
  var done = main(ARGS, ag, log)
  await Promise.race([reached, done.then(function () { FAILED.push('stoppedAt: the run ended without reaching ' + label) })])
  for (var i = 0; i < 50; i++) await null
}
function withDraft(id) {
  CONTRACT[id + ' contract state'] = { ok: true, problem: '', state: 'none', plan: '', priorRounds: 0, lastReport: '' }
  CONTRACT[id + ' draft contract'] = { ok: true, problem: '', noSymbols: false, plan: 'plan_' + id, decisions: [], contradicts: [] }
}
function reviewOf(block, detail) { return { ok: true, problem: '', verdict: 'needs changes', report: 'Block: ' + block + ' — ' + detail + '\nVerdict: needs changes', block: block, blockDetail: detail } }

// a review finding: low or above low severity, with the text to paste in or, when fix is empty, why none can be given
function findingOf(text, low, fix) { return { text: text, low: low, fix: fix || '', why: fix ? '' : 'no text to paste', needsDecision: false, contradicts: [] } }
// a change contract review round's result: its findings, each with its fix, in the report, which ends with the verdict line
function roundOf(verdict, findings) { return { ok: true, problem: '', verdict: verdict, report: findings.map(function (f) { return f.text + (f.fix ? ': paste ' + f.fix : '') }).concat(['Verdict: ' + verdict]).join('\n'), block: '', blockDetail: '', findings: findings } }
// task_B's task review: two rounds each with a finding above low severity and its fix, then the third round's findings
function taskRounds(third) { REVIEWS.task_B = [{ verdict: 'needs changes', findings: [findingOf('t1', false, 'p1')] }, { verdict: 'needs changes', findings: [findingOf('t2', false, 'p2')] }, { verdict: 'needs changes', findings: third }] }
// task_B's change contract: drafted, two review rounds each with a finding above low severity and its fix, then the third round's findings
function contractRounds(third) {
  withDraft('task_B')
  CONTRACT['task_B contract review 1'] = roundOf('needs changes', [findingOf('c1', false, 'p1')])
  CONTRACT['task_B contract review 2'] = roundOf('needs changes', [findingOf('c2', false, 'p2')])
  CONTRACT['task_B contract review 3'] = roundOf('needs changes', third)
}
// on the next run, task_B's contract state is its proposed plan with n rounds saved, the last read back from the round record the stopped run saved
function resumeAt(n) {
  HOOKS['task_B contract state'] = function () {
    var saved = FS[tf('task_B', 2) + '/contract/round-' + n + '/output.json']
    CONTRACT['task_B contract state'] = { ok: true, problem: '', state: 'proposed', plan: 'plan_task_B', priorRounds: n, lastReport: saved.report, lastRound: saved }
  }
}
// a test whose task_B task review (record 'task') or change contract review ('contract') finds the block, with one low-severity finding besides
function blockBesidesLow(record, block) {
  return async function () {
    var low = findingOf('wording', true, 'w')
    if (record === 'task') REVIEWS.task_B = [{ verdict: 'needs changes', findings: [low], block: block, blockDetail: 'd' }]
    else { withDraft('task_B'); CONTRACT['task_B contract review 1'] = Object.assign(reviewOf(block, 'd'), { findings: [low] }) }
    var r = await runOnce()
    var b = r.blocked.find(function (x) { return x.task === 'task_B' })
    eq('blocked for ' + block, b && b.class, block === 'interface' ? 'public interface' : block)
    eq('not accepted', has(record === 'task' ? 'accept task_B' : 'task_B accept contract'), false)
    eq('listed', part('Blocked tasks').indexOf('- task_B: ') >= 0, true)
  }
}
// runs main with an agent that never returns at the first call stop picks: the host stopped the run there; a run that ends without such a call fails the test
async function stoppedWhen(stop) {
  var hit, reached = new Promise(function (res) { hit = res })
  CALLS = []; REVIEWED = {}
  var done = main(ARGS, function (p, o) { if (stop(p, o)) { hit(); return new Promise(function () {}) } return agent(p, o) }, log)
  await Promise.race([reached, done.then(function () { FAILED.push('stoppedWhen: the run ended without reaching its stop') })])
  for (var i = 0; i < 50; i++) await null
}
// task_B's block in a run's result, or undefined
function blockedB(r) { return r.blocked.find(function (x) { return x.task === 'task_B' }) }
// task_B's run log lines of a kind, only those whose what is the one given when one is
function linesOf(kind, what) { return runLog(kind).filter(function (l) { return l.task === 'task_B' && (!what || l.what === what) }) }

var SETTLE_TESTS = {
  'a task review with only low-severity findings in round 1 accepts the task and lists them': async function () {
    REVIEWS.task_B = [{ verdict: 'needs changes', findings: [findingOf('t-wording', true, 'w')] }]
    await runOnce()
    eq('accepted', has('accept task_B'), true)
    eq('no further round', has('revise task_B') || has('review task_B (2)'), false)
    eq('listed', part('Left for the next build').indexOf('- task_B (task review, round 1): t-wording') >= 0, true)
  },
  'a task review with only low-severity findings in round 3 accepts the task and lists them': async function () {
    taskRounds([findingOf('t-wording', true, 'w')])
    await runOnce()
    eq('accepted', has('accept task_B'), true)
    eq('no fixes pasted', has('apply fixes task_B'), false)
    eq('listed', part('Left for the next build').indexOf('- task_B (task review, round 3): t-wording') >= 0, true)
  },
  'a change contract review with only low-severity findings in round 1 accepts it and lists them': async function () {
    withDraft('task_B')
    CONTRACT['task_B contract review 1'] = roundOf('needs changes', [findingOf('c-wording', true, 'w')])
    await runOnce()
    eq('accepted', has('task_B accept contract'), true)
    eq('no further round', has('task_B fix contract 1') || has('task_B pre-round check 2'), false)
    eq('listed', part('Left for the next build').indexOf('- task_B (change contract review, round 1): c-wording') >= 0, true)
  },
  'a change contract review with only low-severity findings in round 3 accepts it and lists them': async function () {
    contractRounds([findingOf('c-wording', true, 'w')])
    await runOnce()
    eq('accepted', has('task_B accept contract'), true)
    eq('no fixes pasted', has('task_B fix contract 3'), false)
    eq('listed', part('Left for the next build').indexOf('- task_B (change contract review, round 3): c-wording') >= 0, true)
  },
  'a finding above low severity sends the task and the change contract to another round, as the run log shows': async function () {
    REVIEWS.task_B = [{ verdict: 'needs changes', findings: [findingOf('t1', false, 'p1')] }]
    withDraft('task_B')
    CONTRACT['task_B contract review 1'] = roundOf('needs changes', [findingOf('c1', false, 'p1')])
    CONTRACT['task_B contract review 2'] = roundOf('ready', [])
    await runOnce()
    eq('rounds', linesOf('review-round').map(function (l) { return [l.what, l.settled] }), [['task review round 1', 'next'], ['task review round 2', 'ready'], ['change contract review round 1', 'next'], ['change contract review round 2', 'ready']])
    eq('fixes', linesOf('review-fixes').map(function (l) { return [l.what, l.ended] }), [['task review round 1', 'applied'], ['change contract review round 1', 'applied']])
  },
  'a low-severity finding fixed in an earlier round is not listed as open': async function () {
    REVIEWS.task_B = [{ verdict: 'needs changes', findings: [findingOf('t1', false, 'p1'), findingOf('t-low-1', true, 'w1')] }, { verdict: 'needs changes', findings: [findingOf('t-low-2', true, 'w2')] }]
    withDraft('task_B')
    CONTRACT['task_B contract review 1'] = roundOf('needs changes', [findingOf('c1', false, 'p1'), findingOf('c-low-1', true, 'w1')])
    CONTRACT['task_B contract review 2'] = roundOf('needs changes', [findingOf('c-low-2', true, 'w2')])
    await runOnce()
    var left = part('Left for the next build')
    eq('accepted', has('accept task_B') && has('task_B accept contract'), true)
    eq('last rounds listed', left.indexOf('- task_B (task review, round 2): t-low-2') >= 0 && left.indexOf('- task_B (change contract review, round 2): c-low-2') >= 0, true)
    eq('earlier lows not listed', left.indexOf('t-low-1') < 0 && left.indexOf('c-low-1') < 0, true)
  },
  'the task and change contract reviews define low severity in the code review\'s words': async function () {
    withDraft('task_B')
    CONTRACT['task_B contract review 1'] = roundOf('ready', [])
    await runOnce()
    var def = 'a finding that changes no behaviour, test, type or interface (wording, naming, comment style) is low severity'
    eq('code review', PROMPTS['task_B review brief 1'].indexOf(def) >= 0, true)
    eq('task review', PROMPTS['review task_B (1)'].indexOf(def) >= 0, true)
    eq('change contract review', PROMPTS['task_B contract review brief 1'].indexOf(def) >= 0, true)
  },
  'the third review round asks each finding for its paste-in fix or why none can be given': async function () {
    taskRounds([findingOf('t3', false, 'p3')])
    contractRounds([findingOf('c3', false, 'p3')])
    await runOnce()
    var last = 'This is the third and last round: give each finding the exact text to paste in, or say in why why none can be given.'
    eq('task review round 3', PROMPTS['review task_B (3)'].indexOf(last) >= 0, true)
    eq('change contract review round 3', PROMPTS['task_B contract review brief 3'].indexOf(last) >= 0, true)
    eq('not before round 3', PROMPTS['review task_B (2)'].indexOf(last) < 0 && PROMPTS['task_B contract review brief 2'].indexOf(last) < 0, true)
  },
  'a task\'s third-round paste-in fixes are applied and the run accepts it': async function () {
    taskRounds([findingOf('t3', false, 'p3')])
    var r = await runOnce()
    eq('fixes pasted', PROMPTS['apply fixes task_B'].indexOf('t3 (fix: p3)') >= 0, true)
    eq('no fourth round', has('review task_B (4)'), false)
    eq('accepted', has('accept task_B'), true)
    eq('acceptance listed', part('Accepted only by the run').indexOf('- task_B (task)') >= 0, true)
    eq('no block', blockedB(r), undefined)
  },
  'a change contract\'s third-round paste-in fixes are applied and the run accepts it': async function () {
    contractRounds([findingOf('c3', false, 'p3')])
    var r = await runOnce()
    eq('fixes pasted', PROMPTS['task_B fix contract 3'].indexOf('c3 (fix: p3)') >= 0, true)
    eq('no fourth round', has('task_B pre-round check 4') || has('task_B contract review 4'), false)
    eq('accepted', has('task_B accept contract'), true)
    eq('acceptance listed', part('Accepted only by the run').indexOf('- plan_task_B (plan)') >= 0, true)
    eq('no block', blockedB(r), undefined)
  },
  'a change contract revision\'s third-round paste-in fixes are applied and the run accepts it, listing its low findings': async function () {
    sendBack()
    CONTRACT['task_A revision contract review 1'] = roundOf('needs changes', [findingOf('r1', false, 'p1')])
    CONTRACT['task_A revision contract review 2'] = roundOf('needs changes', [findingOf('r2', false, 'p2')])
    CONTRACT['task_A revision contract review 3'] = roundOf('needs changes', [findingOf('r3', false, 'p3'), findingOf('r-low', true, '')])
    var r = await runOnce()
    var fix = CALLS.indexOf('task_A revision fix contract 3'), check = CALLS.indexOf('task_A revision post-fix check'), acc = CALLS.indexOf('task_A revision accept contract')
    eq('fixes pasted', (PROMPTS['task_A revision fix contract 3'] || '').indexOf('r3 (fix: p3)') >= 0, true)
    eq('built after the fixes, then accepted', fix >= 0 && fix < check && check < acc, true)
    eq('no fourth round', has('task_A revision pre-round check 4') || has('task_A revision contract review 4'), false)
    eq('re-planned', has('task_A revision plan'), true)
    eq('listed', part('Left for the next build').indexOf('- task_A (change contract revision review, round 3): r-low') >= 0, true)
    eq('no block', r.blocked.find(function (b) { return b.task === 'task_A' }), undefined)
  },
  'a change contract\'s examples are built once more after the third round\'s fixes and before it is accepted': async function () {
    contractRounds([findingOf('c3', false, 'p3')])
    await runOnce()
    var fix = CALLS.indexOf('task_B fix contract 3'), check = CALLS.indexOf('task_B post-fix check'), acc = CALLS.indexOf('task_B accept contract')
    eq('built between', fix >= 0 && fix < check && check < acc, true)
    eq('logged', linesOf('review-fixes', 'change contract review round 3').map(function (l) { return [l.ended, l.examplesBuilt] }), [['applied', true]])
  },
  'examples that don\'t build after the third round\'s fixes block the change contract': async function () {
    contractRounds([findingOf('c3', false, 'p3')])
    CONTRACT['task_B post-fix check'] = { ok: true, problem: '', passed: false, report: 'x/a.go:3: undefined: Ctx' }
    var r = await runOnce()
    var b = blockedB(r)
    eq('reason', b && b.reason, "plan_task_B and task_B: the change contract's examples don't build")
    eq('class', b && b.class, 'examples do not build')
    eq('not accepted', has('task_B accept contract'), false)
    eq('listed', part('Blocked tasks').indexOf("- task_B: plan_task_B and task_B: the change contract's examples don't build") >= 0, true)
  },
  'a third-round fix that needs a decision blocks the change contract': async function () {
    contractRounds([Object.assign(findingOf('c3', false, 'p3'), { needsDecision: true })])
    var r = await runOnce()
    var b = blockedB(r)
    eq('reason', b && b.reason, "plan_task_B and task_B: review didn't settle the change contract after the third round: a fix needs a decision")
    eq('verdict', b && b.lastVerdict, 'needs changes')
    eq('open findings', b && b.openFindings, ['c3: paste p3\nVerdict: needs changes'])
    eq('no fixes applied', has('task_B fix contract 3'), false)
    eq('listed', part('Blocked tasks').indexOf("a fix needs a decision (last review verdict: needs changes)\n  - c3: paste p3") >= 0, true)
  },
  'a third-round fix that contradicts an accepted record blocks the task': async function () {
    taskRounds([Object.assign(findingOf('t3', false, 'p3'), { contradicts: ['dec_y'] })])
    var r = await runOnce()
    var b = blockedB(r)
    eq('reason', b && b.reason, "task_B: review didn't settle it after the third round: a fix contradicts dec_y")
    eq('verdict', b && b.lastVerdict, 'needs changes')
    eq('open findings', b && b.openFindings, ['t3 (fix: p3)'])
    eq('no fixes applied', has('apply fixes task_B'), false)
    eq('listed', part('Blocked tasks').indexOf("- task_B: task_B: review didn't settle it after the third round: a fix contradicts dec_y (last review verdict: needs changes)\n  - t3 (fix: p3)") >= 0, true)
  },
  'a low-severity finding with no paste-in fix doesn\'t block the third round': async function () {
    contractRounds([findingOf('c3', false, 'p3'), findingOf('c-low', true, '')])
    var r = await runOnce()
    eq('accepted', has('task_B accept contract'), true)
    eq('no block', blockedB(r), undefined)
    eq('listed', part('Left for the next build').indexOf('- task_B (change contract review, round 3): c-low') >= 0, true)
  },
  'a task trace block stands with only low-severity findings besides': blockBesidesLow('task', 'trace'),
  'a task scope block stands with only low-severity findings besides': blockBesidesLow('task', 'scope'),
  'a change contract trace block stands with only low-severity findings besides': blockBesidesLow('contract', 'trace'),
  'a change contract scope block stands with only low-severity findings besides': blockBesidesLow('contract', 'scope'),
  'a change contract public interface block stands with only low-severity findings besides': blockBesidesLow('contract', 'interface'),
  'a third-round apply step that fails blocks the change contract': async function () {
    contractRounds([findingOf('c3', false, 'p3')])
    FAIL['task_B fix contract 3'] = true
    var r = await runOnce()
    var b = blockedB(r)
    eq('reason', b && b.reason, "plan_task_B and task_B: round 3's paste-in fixes were not applied: the step that applies them failed")
    eq('logged', linesOf('review-fixes', 'change contract review round 3').map(function (l) { return l.ended }), ['failed: failed: task_B fix contract 3'])
    eq('not accepted', has('task_B accept contract'), false)
    eq('listed', part('Blocked tasks').indexOf("- task_B: plan_task_B and task_B: round 3's paste-in fixes were not applied") >= 0, true)
  },
  'a paste-in fix the drafter couldn\'t apply blocks the task': async function () {
    taskRounds([findingOf('t3', false, 'p3')])
    CONTRACT['apply fixes task_B'] = { ok: true, problem: '', task: 'task_B', decisions: [], contradicts: [], left: ['p3: its text is not in the task'] }
    var r = await runOnce()
    var b = blockedB(r)
    eq('reason', b && b.reason, "task_B: round 3's paste-in fixes were not applied: the drafter left p3: its text is not in the task")
    eq('logged', linesOf('review-fixes', 'task review round 3').map(function (l) { return [l.ended, l.left] }), [['left', ['p3: its text is not in the task']]])
    eq('not accepted', has('accept task_B'), false)
    eq('listed', part('Blocked tasks').indexOf("- task_B: task_B: round 3's paste-in fixes were not applied") >= 0, true)
  },
  'a run stopped after a change contract\'s third round applies its fixes when started again': async function () {
    contractRounds([findingOf('c3', false, 'p3')])
    await stoppedAt('task_B fix contract 3')
    resumeAt(3)
    await runOnce()
    eq('applied in this pass', CALLS.filter(function (c) { return c === 'task_B fix contract 3' }).length, 1)
    eq('logged', linesOf('review-fixes', 'change contract review round 3').map(function (l) { return l.ended }), ['applied'])
    eq('no fourth round', has('task_B pre-round check 4') || has('task_B contract review 4'), false)
    eq('accepted', has('task_B accept contract'), true)
  },
  'a run stopped after a change contract\'s low-only round 1 accepts it when started again': async function () {
    withDraft('task_B')
    CONTRACT['task_B contract review 1'] = roundOf('needs changes', [findingOf('c-wording', true, 'w')])
    await stoppedAt('task_B accept contract')
    resumeAt(1)
    await runOnce()
    eq('no further round', has('task_B fix contract 1') || has('task_B resume fix contract') || has('task_B pre-round check 2'), false)
    eq('accepted', has('task_B accept contract'), true)
    eq('listed', part('Left for the next build').indexOf('- task_B (change contract review, round 1): c-wording') >= 0, true)
  },
  'a run stopped after a change contract\'s low-only round 2 accepts it when started again': async function () {
    withDraft('task_B')
    CONTRACT['task_B contract review 1'] = roundOf('needs changes', [findingOf('c1', false, 'p1')])
    CONTRACT['task_B contract review 2'] = roundOf('needs changes', [findingOf('c-wording', true, 'w')])
    await stoppedAt('task_B accept contract')
    resumeAt(2)
    await runOnce()
    eq('no further round', has('task_B fix contract 2') || has('task_B resume fix contract') || has('task_B pre-round check 3'), false)
    eq('accepted', has('task_B accept contract'), true)
    eq('listed', part('Left for the next build').indexOf('- task_B (change contract review, round 2): c-wording') >= 0, true)
  },
  'a run stopped after a change contract\'s third-round fixes were applied doesn\'t apply them twice': async function () {
    contractRounds([findingOf('c3', false, 'p3')])
    await stoppedAt('task_B accept contract')
    resumeAt(3)
    await runOnce()
    eq('saved as applied', FS[tf('task_B', 2) + '/contract/round-3/output.json'].fixed, true)
    eq('not applied again', has('task_B fix contract 3'), false)
    eq('no fourth round', has('task_B pre-round check 4') || has('task_B contract review 4'), false)
    eq('accepted', has('task_B accept contract'), true)
  },
  'a run started again still blocks a third round it can\'t settle': async function () {
    contractRounds([findingOf('c3', false, '')])
    await stoppedAt('record 02-task_B/contract')
    resumeAt(3)
    var r = await runOnce()
    var b = blockedB(r)
    eq('reason', b && b.reason, "plan_task_B and task_B: review didn't settle the change contract after the third round: a finding above low severity has no paste-in fix")
    eq('verdict', b && b.lastVerdict, 'needs changes')
    eq('open findings', b && b.openFindings, ['c3\nVerdict: needs changes'])
    eq('not accepted', has('task_B accept contract'), false)
    eq('listed', part('Blocked tasks').indexOf("a finding above low severity has no paste-in fix (last review verdict: needs changes)\n  - c3") >= 0, true)
  },
  'a run started again still blocks a saved third round marked not reproduced that it can\'t settle': async function () {
    contractRounds([])
    CONTRACT['task_B contract review 3'] = roundOf('not reproduced', [findingOf('c3', false, '')])
    await stoppedAt('record 02-task_B/contract')
    resumeAt(3)
    var r = await runOnce()
    var b = blockedB(r)
    eq('reason', b && b.reason, "plan_task_B and task_B: review didn't settle the change contract after the third round: a finding above low severity has no paste-in fix")
    eq('not accepted', has('task_B accept contract'), false)
  },
  'a run stopped after a third round marked not reproduced applies its fixes when started again': async function () {
    contractRounds([])
    CONTRACT['task_B contract review 3'] = roundOf('not reproduced', [findingOf('c3', false, 'p3')])
    await stoppedAt('task_B fix contract 3')
    resumeAt(3)
    await runOnce()
    eq('applied', has('task_B fix contract 3'), true)
    eq('built', has('task_B post-fix check'), true)
    eq('accepted', has('task_B accept contract'), true)
  },
  'a run stopped after a round 1 marked not reproduced runs the next round when started again': async function () {
    withDraft('task_B')
    CONTRACT['task_B contract review 1'] = roundOf('not reproduced', [findingOf('c1', false, 'p1')])
    CONTRACT['task_B contract review 2'] = roundOf('ready', [])
    await stoppedAt('task_B fix contract 1')
    resumeAt(1)
    await runOnce()
    eq('fixed', has('task_B resume fix contract'), true)
    eq('next round', has('task_B contract review 2'), true)
    eq('accepted', has('task_B accept contract'), true)
  },
  'the change contract state step types the saved round it reads back': async function () {
    withDraft('task_B')
    CONTRACT['task_B contract review 1'] = roundOf('ready', [])
    await runOnce()
    var lr = OPTS['task_B contract state'].schema.properties.lastRound
    eq('type', lr.type, ['object', 'null'])
    eq('required', lr.required, ['verdict', 'findings', 'report', 'fixed'])
    eq('findings', lr.properties.findings.items.required.indexOf('low') >= 0, true)
  },
  'a change contract\'s third-round drafter applies the structured paste-in fixes, not the report\'s prose': async function () {
    contractRounds([findingOf('c3', false, 'p3'), findingOf('c-low', true, '')])
    CONTRACT['task_B contract review 3'].report = 'c-prose: paste other (Contradicts dec_z)\nVerdict: needs changes'
    await runOnce()
    var p = PROMPTS['task_B fix contract 3'] || ''
    eq('structured fix given', p.indexOf('1. c3 (fix: p3)') >= 0, true)
    eq('prose not given', p.indexOf('c-prose') < 0, true)
    eq('low with no fix not given', p.indexOf('c-low') < 0, true)
    eq('accepted', has('task_B accept contract'), true)
  },
  'a task\'s low-severity finding with no paste-in fix doesn\'t block the third round': async function () {
    taskRounds([findingOf('t3', false, 'p3'), findingOf('t-low', true, '')])
    var r = await runOnce()
    eq('accepted', has('accept task_B'), true)
    eq('no block', blockedB(r), undefined)
    eq('listed', part('Left for the next build').indexOf('- task_B (task review, round 3): t-low') >= 0, true)
    eq('not pasted', (PROMPTS['apply fixes task_B'] || '').indexOf('t-low') < 0, true)
  },
  'a third-round apply step that fails blocks the task': async function () {
    taskRounds([findingOf('t3', false, 'p3')])
    FAIL['apply fixes task_B'] = true
    var r = await runOnce()
    var b = blockedB(r)
    eq('reason', b && b.reason, "task_B: round 3's paste-in fixes were not applied: the step that applies them failed")
    eq('logged', linesOf('review-fixes', 'task review round 3').map(function (l) { return l.ended }), ['failed: failed: apply fixes task_B'])
    eq('not accepted', has('accept task_B'), false)
    eq('listed', part('Blocked tasks').indexOf("- task_B: task_B: round 3's paste-in fixes were not applied") >= 0, true)
  },
  'a paste-in fix the drafter couldn\'t apply blocks the change contract': async function () {
    contractRounds([findingOf('c3', false, 'p3')])
    CONTRACT['task_B fix contract 3'] = { ok: true, problem: '', noSymbols: false, plan: 'plan_task_B', decisions: [], contradicts: [], left: ['p3: its text is not in the plan'] }
    var r = await runOnce()
    var b = blockedB(r)
    eq('reason', b && b.reason, "plan_task_B and task_B: round 3's paste-in fixes were not applied: the drafter left p3: its text is not in the plan")
    eq('logged', linesOf('review-fixes', 'change contract review round 3').map(function (l) { return [l.ended, l.left] }), [['left', ['p3: its text is not in the plan']]])
    eq('not built', has('task_B post-fix check'), false)
    eq('not accepted', has('task_B accept contract'), false)
  },
  'a low-severity finding\'s third-round fix that needs a decision blocks the task': async function () {
    taskRounds([findingOf('t3', false, 'p3'), Object.assign(findingOf('t-low', true, 'w'), { needsDecision: true })])
    var r = await runOnce()
    var b = blockedB(r)
    eq('reason', b && b.reason, "task_B: review didn't settle it after the third round: a fix needs a decision")
    eq('no fixes applied', has('apply fixes task_B'), false)
    eq('not accepted', has('accept task_B'), false)
  },
  'the end-of-run list holds the low findings of both reviews across a stop': async function () {
    REVIEWS.task_B = [{ verdict: 'needs changes', findings: [findingOf('t-wording', true, 'w')] }]
    withDraft('task_B')
    CONTRACT['task_B contract review 1'] = roundOf('needs changes', [findingOf('c-wording', true, 'w')])
    await stoppedAt('task_B review brief 1')
    await runOnce()
    var left = part('Left for the next build')
    eq('task review', left.indexOf('- task_B (task review, round 1): t-wording') >= 0, true)
    eq('change contract review', left.indexOf('- task_B (change contract review, round 1): c-wording') >= 0, true)
  },
  'a run stopped after a change contract\'s third-round fixes but before they were saved tells the drafter not to paste them twice': async function () {
    contractRounds([findingOf('c3', false, 'p3')])
    var seen = 0
    await stoppedWhen(function (p, o) { return o.label === 'record contract/round-3' && ++seen === 2 })
    resumeAt(3)
    await runOnce()
    eq('told', PROMPTS['task_B fix contract 3'].indexOf("A fix whose text to paste in already stands in the plan in place of the text it replaces is applied") >= 0, true)
    eq('accepted', has('task_B accept contract'), true)
  },
  'a run started again settles a saved round whose report the state step read back with other whitespace': async function () {
    withDraft('task_B')
    CONTRACT['task_B contract review 1'] = roundOf('needs changes', [findingOf('c1', false, 'p1')])
    CONTRACT['task_B contract review 2'] = roundOf('needs changes', [findingOf('c-wording', true, 'w')])
    await stoppedAt('task_B accept contract')
    HOOKS['task_B contract state'] = function () {
      var saved = FS[tf('task_B', 2) + '/contract/round-2/output.json']
      CONTRACT['task_B contract state'] = { ok: true, problem: '', state: 'proposed', plan: 'plan_task_B', priorRounds: 2, lastReport: saved.report + '\n', lastRound: saved }
    }
    await runOnce()
    eq('no further round', has('task_B resume fix contract') || has('task_B pre-round check 3'), false)
    eq('accepted', has('task_B accept contract'), true)
    eq('listed', part('Left for the next build').indexOf('- task_B (change contract review, round 2): c-wording') >= 0, true)
  },
  'a run stopped after a change contract\'s third round was recorded but before it was logged applies its fixes when started again': async function () {
    contractRounds([findingOf('c3', false, 'p3')])
    await stoppedWhen(function (p, o) { return o.label === 'save run log' && p.indexOf('"what":"change contract review round 3"') >= 0 })
    resumeAt(3)
    await runOnce()
    eq('applied', has('task_B fix contract 3'), true)
    eq('no fourth round', has('task_B pre-round check 4') || has('task_B contract review 4'), false)
    eq('accepted', has('task_B accept contract'), true)
  },
  'a run stopped as a change contract was accepted still lists its low findings': async function () {
    withDraft('task_B')
    CONTRACT['task_B contract review 1'] = roundOf('needs changes', [findingOf('c-wording', true, 'w')])
    await stoppedAt('task_B accept contract')
    HOOKS['task_B contract state'] = function () { CONTRACT['task_B contract state'] = { ok: true, problem: '', state: 'ready', plan: 'plan_task_B', priorRounds: 0, lastReport: '' } }
    await runOnce()
    eq('no further round', has('task_B pre-round check 1') || has('task_B accept contract'), false)
    eq('listed', part('Left for the next build').indexOf('- task_B (change contract review, round 1): c-wording') >= 0, true)
  },
  'a low-severity finding the run fixed in round 3 is not listed as open': async function () {
    contractRounds([findingOf('c3', false, 'p3'), findingOf('c-low', true, 'w')])
    await runOnce()
    eq('accepted', has('task_B accept contract'), true)
    eq('not listed', part('Left for the next build').indexOf('c-low') < 0, true)
  },
}
// the settle tests run with TESTS, so a runAll that lists TESTS runs them too
Object.assign(TESTS, SETTLE_TESTS)

async function runAll() {
  var all = Object.assign({}, TESTS, REVISION_TESTS)
  var names = Object.keys(all).filter(function (n) { return !ONLY || new RegExp(ONLY).test(n) })
  if (!names.length) throw new Error('no workflow test matches ' + ONLY)
  for (var i = 0; i < names.length; i++) {
    reset()
    var before = FAILED.length
    try { await all[names[i]]() } catch (e) { FAILED.push(names[i] + ': threw ' + e.message) }
    print((FAILED.length === before ? 'ok   ' : 'FAIL ') + names[i])
  }
  FAILED.forEach(function (f) { print(f) })
  if (FAILED.length) throw new Error(FAILED.length + ' workflow test(s) failed')
  print('workflowtest: all ' + names.length + ' passed')
}
runAll()
