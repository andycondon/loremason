// A fake run environment for the build workflow: the run folder is a map from
// path to parsed JSON, the branch's history is a list, and each agent is a stub
// chosen by label. It mirrors what the workflow's prompts ask the run steps to
// do, so a test proves the workflow's own rules, not the agents.
var ARGS = { prd: 'prd_x', product: 'p', productFolder: '/p', workspace: '/ws', runID: 'R', runFolder: '/ws/.loremason/runs/R', baseCommit: 'c0', worktree: '/ws/.worktrees/R', branch: 'R', pluginRoot: '/pl', passStartedAt: '2026-01-02T03:04:05Z' }
var RF = ARGS.runFolder
var STAGE_NAMES = ['contract', 'measure', 'plan', 'waves', 'rounds']
var ACTOR_FAKE = 'run:R'
var CHOICES = {}
var FS, GIT, CALLS, FAIL, PLANS, REVIEWED, LOG, STATUS, NOPRODUCT, DEPS, REVIEWS, CONTRA, CONTRACT, PROMPTS, OPTS, CONTRACTOF, UNCOVERED, CWRONG, CWTEXT, DERIVED, INFLIGHT, MAXINFLIGHT, BRIEFLINE, FILES, WAVE0, REPORTED, CHECKOUTS, GATE, TOOLS, FIXED, SUITE, EMPTYPICK, HOOKS, CUT, RECUT, MISFIT, MEASURE, MEASURERUN, SLOW, FIXPLANS, FIXPLANBY, SLOWCMD, DECISIONS, REQS, SETBY, DECS, USAGE, COVUNKNOWN
// OUTLINES: the pre-planner's outline titles, in build order; DIRTY: the files left uncommitted in the run worktree; SWEPT: by implementer label, the uncommitted files its commit took in
var OUTLINES, DIRTY, SWEPT
var DEFAULT_TOOLS = ['format', 'build', 'check', 'api', 'test'].map(function (n) { return { name: n, role: 'gate', command: 'run-' + n } })

function reset() { FS = {}; GIT = ['base']; CALLS = []; FAIL = {}; PLANS = {}; REVIEWED = {}; LOG = []; STATUS = {}; NOPRODUCT = {}; DEPS = {}; REVIEWS = {}; CONTRA = {}; CONTRACT = {}; CHOICES = {}; PROMPTS = {}; OPTS = {}; CONTRACTOF = {}; UNCOVERED = {}; CWRONG = {}; CWTEXT = {}; DERIVED = {}; INFLIGHT = 0; MAXINFLIGHT = 0; BRIEFLINE = {}; FILES = {}; WAVE0 = {}; REPORTED = {}; CHECKOUTS = []; GATE = {}; TOOLS = {}; FIXED = {}; SUITE = {}; EMPTYPICK = {}; HOOKS = {}; CUT = {}; RECUT = {}; MISFIT = {}; MEASURE = {}; MEASURERUN = {}; SLOW = {}; FIXPLANS = {}; FIXPLANBY = {}; SLOWCMD = {}; DECISIONS = {}; REQS = {}; SETBY = {}; DECS = {}; USAGE = {}; COVUNKNOWN = {}; OUTLINES = ['A', 'B', 'C']; DIRTY = []; SWEPT = {} }
function head() { return 'c' + (GIT.length - 1) }
// the GIT indexes of the commits the ranges name, in order, as git log run on each range in turn gives them: 'cA..cB' or 'cA..HEAD' is the commits after A up to B; not leaves out those up to index not
function rangeIndexes(ranges, not) {
  var out = []
  ranges.forEach(function (r) {
    var m = r.match(/^c(\d+)\.\.(?:c(\d+)|HEAD)$/)
    var to = m[2] === undefined ? GIT.length - 1 : parseInt(m[2])
    for (var i = Math.max(parseInt(m[1]), not || 0) + 1; i <= to; i++) out.push(i)
  })
  return out
}
function planOf(id) {
  return PLANS[id] || [{ id: 'B1', wave: 1, title: 't1', brief: 'do 1', model: 'sonnet', test: 't', bounds: { symbols: [], helperFiles: [], packages: [], files: ['f1'] } }, { id: 'B2', wave: 2, title: 't2', brief: 'do 2', model: 'sonnet', test: 't', bounds: { symbols: [], helperFiles: [], packages: [], files: ['f2'] } }]
}
function log(s) { LOG.push(s) }
// quotedArgs returns the single-quoted words of a shell command, unquoted, in order
function quotedArgs(cmd) { return (cmd.match(/'(?:[^']|'\\'')*'/g) || []).map(function (q) { return q.slice(1, -1).split("'\\''").join("'") }) }
function tf(id, pos) { return RF + '/tasks/' + String(pos).padStart(2, '0') + '-' + id }
function work() { return CALLS.filter(function (c) { return c.indexOf('record ') !== 0 && c !== 'resume state' }) }

function savedStages(TF) {
  var saved = []
  STAGE_NAMES.forEach(function (n) {
    var o = FS[TF + '/' + n + '/output.json']
    if (!o || !o.ok) return
    if (n === 'plan') { var i = FS[TF + '/plan/input.json']; if (!i || !i.setup || !i.setup.taskStart) return }
    saved.push(n)
  })
  return saved
}

function blockOf(TF, withClass) {
  var b = FS[TF + '/block/output.json']
  if (!(b && b.blocked && b.kind === 'blocked')) return undefined
  var o = { reason: b.reason, lastVerdict: b.lastVerdict, openFindings: b.openFindings }
  if (withClass) o.class = b.class || 'other'
  return o
}

function waveState(base) {
  var briefKeys = Object.keys(FS).filter(function (k) { return k.indexOf(base) === 0 && /^[^/]+\/output\.json$/.test(k.slice(base.length)) })
  var passed = briefKeys.filter(function (k) { return FS[k].gatePassed })
    .map(function (k) { return k.split('/').slice(-2)[0] })
  var implemented = briefKeys.filter(function (k) { return FS[k].implemented && !FS[k].gatePassed })
    .map(function (k) { return { id: k.split('/').slice(-2)[0], waveStart: FS[k].waveStart, result: FS[k].result } })
  var failed = briefKeys.filter(function (k) { return !FS[k].gatePassed && !FS[k].implemented })
    .map(function (k) { var o = FS[k]; return { id: k.split('/').slice(-2)[0], waveStart: o.waveStart || '', restarts: o.restarts || 0, recuts: o.recuts || 0, problem: o.problem || '', gate: o.gate || [], commits: o.commits || [], result: o.result === undefined ? null : o.result } })
  return { passed: passed, implemented: implemented, failed: failed }
}

function roundsOf(TF) {
  var ns = {}
  Object.keys(FS).forEach(function (k) { if (k.indexOf(TF + '/round-') === 0) ns[parseInt(k.slice((TF + '/round-').length))] = true })
  return Object.keys(ns).map(Number).sort(function (a, b) { return a - b }).map(function (n) {
    var RD = TF + '/round-' + n, saved = []
    ;['slow-tests', 'review', 'fix-plan', 'fix-waves'].forEach(function (st) { var o = FS[RD + '/' + st + '/output.json']; if (o && o.ok) saved.push(st) })
    var has = function (st) { return saved.indexOf(st) >= 0 }
    return { n: n, saved: saved, slow: has('slow-tests') ? FS[RD + '/slow-tests/output.json'] : null, review: has('review') ? FS[RD + '/review/output.json'] : null,
      fixPlan: has('fix-plan') ? FS[RD + '/fix-plan/output.json'].briefs.map(function (b) { var c = Object.assign({}, b); delete c.inline; return c }) : [], fixWaves: waveState(RD + '/fix-waves/briefs/') }
  })
}

// a task's saved revision, as the resume prompt reads it: the contract-wrong record's revision, with the re-plan's briefs and the revision waves' briefs
function revisionOf(TF) {
  var r = (FS[TF + '/contract-wrong/output.json'] || {}).revision
  if (!r) return null
  var p = FS[TF + '/revision/plan/output.json']
  var wv = waveState(TF + '/revision/waves/briefs/')
  return Object.assign({}, r, { briefs: p && p.ok ? p.briefs : [], passed: wv.passed, implemented: wv.implemented, failed: wv.failed })
}

// resume reads the run folder as the prompt asks: a field the prompt doesn't name is left out, so a test catches a prompt that omits one
function resume(prompt) {
  var asks = function (s) { return !prompt || prompt.indexOf(s) >= 0 }
  var WT = RF + '/write-tasks'
  var o = FS[WT + '/output.json'], t = FS[WT + '/tasks.json']
  var w = { saved: !!(o && o.ok && t), tasksSaved: !!t, tasks: t ? t.tasks : [], symbolsCommand: o && o.ok ? o.symbolsCommand || '' : '', dependsOn: t && t.dependsOn || {}, blocked: t && t.blocked || [], decisions: t && t.decisions || [], logged: (FS[RF + '/run-log.jsonl'] || []).some(function (l) { return l.kind === 'write-tasks' }) }
  var tasks = (t ? t.tasks : []).map(function (id, i) {
    var TF = tf(id, i + 1), saved = savedStages(TF), hasPlan = saved.indexOf('plan') >= 0
    var pin = FS[TF + '/plan/input.json']
    var wv = waveState(TF + '/waves/briefs/'), passed = wv.passed, implemented = wv.implemented, failed = wv.failed
    return {
      implemented: implemented, failed: failed, id: id, saved: saved, taskStart: hasPlan ? pin.setup.taskStart : '', trailer: hasPlan ? pin.trailer : '',
      measure: saved.indexOf('measure') >= 0 ? FS[TF + '/measure/output.json'] : null,
      spans: (FS[TF + '/spans/output.json'] || {}).spans || [],
      contract: hasPlan && asks('.setup.contract') ? (pin.setup.contract || '') : '',
      briefs: hasPlan ? FS[TF + '/plan/output.json'].briefs.map(function (b) { return { id: b.id, wave: b.wave, title: b.title, model: b.model, test: b.test, bounds: b.bounds, derived: b.derived } }) : [],
      contractWrong: (FS[TF + '/contract-wrong/output.json'] || {}).count || 0, contractActions: (FS[TF + '/contract-wrong/output.json'] || {}).actions || [],
      revision: asks('revision/waves/briefs/') ? revisionOf(TF) : null,
      block: blockOf(TF, asks('openFindings, class}')), passed: passed, rounds: roundsOf(TF),
    }
  })
  return { ok: true, problem: '', head: head(), writeTasks: w, tasks: tasks }
}

async function agent(prompt, opts) {
  var L = opts.label
  CALLS.push(L)
  PROMPTS[L] = prompt
  OPTS[L] = opts
  if (HOOKS[L]) HOOKS[L]()
  if (FAIL[L]) return { ok: false, problem: 'failed: ' + L }
  if (L.indexOf('record ') === 0) {
    // the one command the step is told to run: mkdir -p 'D' && printf '%s' 'IN' | jq . > 'D/input.json' && printf '%s' 'OUT' | jq . > 'D/output.json'
    var cmd = prompt.slice(prompt.indexOf('mkdir -p '))
    var q = quotedArgs(cmd)
    FS[q[0] + '/input.json'] = JSON.parse(q[2])
    FS[q[0] + '/output.json'] = JSON.parse(q[5])
    return { ok: true, problem: '' }
  }
  if (L === 'resume state') return resume(prompt)
  if (L === 'pre-planner') return { ok: true, problem: '', initiative: 'x', outlines: OUTLINES.map(function (t) { return { title: t, delivers: t, requirements: [], dependsOn: (DEPS[t] || []) } }) }
  if (L.indexOf('draft ') === 0) return { ok: true, problem: '', task: 'task_' + L.slice(6), decisions: DECS[L] || [], contradicts: CONTRA[L.slice(6)] || [] }
  if (L.indexOf('revise task_') === 0) return { ok: true, problem: '', task: L.slice(7), decisions: [], contradicts: CONTRA[L.slice(13)] || [] }
  if (L.indexOf('review task_') === 0) {
    var m = L.match(/^review (task_\w+) \((\d+)\)$/)
    var rr = (REVIEWS[m[1]] || [])[parseInt(m[2]) - 1] || {}
    var rf = (rr.findings || []).map(function (f) { return typeof f === 'string' ? { text: f, low: false, fix: 'paste ' + f, why: '', needsDecision: false, contradicts: [] } : f })
    return { ok: true, problem: '', verdict: rr.verdict || 'ready', findings: rf, block: rr.block || '', blockDetail: rr.blockDetail || '' }
  }
  if (L.indexOf('accept ') === 0) return { ok: true, problem: '', accepted: true }
  // the run's usage, as run-usage.sh gives it: each label asked for that an agent ran under, with 2 turns and 100 output tokens unless USAGE names it (USAGE[label] false: not available); USAGE.notFound: no journal found; USAGE.fail: the step fails
  if (L.indexOf('read run usage ') === 0) {
    if (USAGE.fail) return { ok: false, problem: 'failed: ' + L }
    if (USAGE.notFound) return { ok: true, problem: '', usage: { found: false, agents: 0, notAvailable: 0, total: { input: 0, cacheCreation: 0, cacheRead: 0, output: 0 }, labels: [] } }
    var quoted = prompt.slice(prompt.indexOf("run-usage.sh' ") + 14).match(/'(?:[^']|'\\'')*'/g).map(function (q) { return q.slice(1, -1).split("'\\''").join("'") })
    var ran = quoted.slice(1).filter(function (l) { return CALLS.indexOf(l) >= 0 })
    var labels = ran.map(function (l) {
      if (USAGE[l] === false) return { label: l, available: false }
      var e = USAGE[l] || {}
      return { label: l, available: true, turns: e.turns || 2, tokens: { input: 10, cacheCreation: 0, cacheRead: 5, output: e.output || 100 } }
    })
    var okl = labels.filter(function (x) { return x.available })
    var out = okl.reduce(function (a, x) { return a + x.tokens.output }, 0) + (USAGE.other || 0)
    return { ok: true, problem: '', usage: { found: true, agents: labels.length, notAvailable: labels.length - okl.length, total: { input: 10 * okl.length, cacheCreation: 0, cacheRead: 5 * okl.length, output: out }, labels: labels } }
  }
  if (L === 'save run log') {
    // printf '%s\n' 'LINE' ... >> 'FILE': the quoted args after the format, less the file
    var lines = quotedArgs(prompt.slice(prompt.indexOf("printf '%s\\n' "))).slice(1, -1)
    FS[RF + '/run-log.jsonl'] = (FS[RF + '/run-log.jsonl'] || []).concat(lines.map(function (x) { return JSON.parse(x) }))
    return { ok: true, problem: '' }
  }
  if (L === 'read run log') return { ok: true, problem: '', lines: (FS[RF + '/run-log.jsonl'] || []).slice() }
  if (L === 'add scorecard to efficiency notes') {
    // grep -qF ' RUN ' 'NOTES' 2>/dev/null || printf '%s\n' 'LINE' >> 'NOTES'
    var eq3 = quotedArgs(prompt.slice(prompt.indexOf('grep -qF ')))
    var runID = eq3[0].trim(), ep = eq3[1]
    if (!(FS[ep] || []).some(function (l) { return l.indexOf(' ' + runID + ' ') >= 0 })) FS[ep] = (FS[ep] || []).concat([eq3[3]])
    return { ok: true, problem: '' }
  }
  if (L === 'save end-of-run list') { FS[RF + '/end-of-run.md'] = quotedArgs(prompt.slice(prompt.indexOf("printf '%s' ")))[1]; return { ok: true, problem: '' } }
  if (L === 'save tasks') { FS[RF + '/write-tasks/tasks.json'] = JSON.parse(quotedArgs(prompt.slice(prompt.indexOf("printf '%s' ")))[1]); return { ok: true, problem: '' } }
  if (L === 'save symbols') return { ok: true, problem: '', tasks: [], symbolsCommand: '' }
  if (L === 'read decisions') {
    var dl = prompt.split('Decision IDs by task:\n')[1].split('\n\nContradicted:\n')[0].split('\n').filter(function (x) { return x })
    var out = []
    dl.forEach(function (row) {
      var parts = row.split(': '), ids = parts[1].split(' ')
      ids.forEach(function (i) { var d = DECISIONS[i] || {}; out.push({ id: i, task: parts[0], title: d.title || 'title ' + i, status: d.status || 'proposed', options: d.options || [], against: d.against || [] }) })
    })
    var cl = prompt.split('\n\nContradicted:\n')[1].split('\n')[0].split(' ').filter(function (x) { return x && x !== 'none' })
    return { ok: true, problem: '', decisions: out, requirements: cl.filter(function (x) { return REQS[x] }) }
  }
  if (L === 'read acceptances') {
    var ac = prompt.split('IDs:\n')[1].split('\n').filter(function (x) { return x })
    return { ok: true, problem: '', acceptances: ac.filter(function (i) { return (STATUS[i] || 'accepted') === 'accepted' && (SETBY[i] || ACTOR_FAKE) === ACTOR_FAKE }).map(function (i) { return { id: i, type: /^plan_/.test(i) ? 'plan' : 'task', title: 'title ' + i } }) }
  }
  if (/ task check$/.test(L)) { var cid = L.split(' ')[0]; return { ok: true, problem: '', status: STATUS[cid] || 'accepted', namesProduct: !NOPRODUCT[cid] } }
  if (CONTRACT[L]) return CONTRACT[L]
  // the examples build after round 3's fixes unless a test says otherwise
  if (/ post-fix check$/.test(L)) return { ok: true, problem: '', passed: true, report: '' }
  if (/ pre-round check \d$/.test(L)) return { ok: true, problem: '', passed: true, report: '' }
  if (/ contract review brief \d$/.test(L)) return { ok: true, problem: '', brief: 'brief' }
  if (/ contract review \d$/.test(L)) return { ok: true, problem: '', verdict: 'needs changes', report: 'Verdict: needs changes', block: '', blockDetail: '' }
  if (/ contract/.test(L)) return { ok: true, problem: '', state: 'none', plan: '', priorRounds: 0, lastReport: '', noSymbols: true }
  if (/ plan setup$/.test(L)) return { ok: true, problem: '', taskStart: head(), trailer: 'none', contract: CONTRACTOF[L.split(' ')[0]] || '' }
  if (/ wave \d+ start$/.test(L)) return { ok: true, problem: '', head: head() }
  if (/ wave \d+ suite$/.test(L)) return SUITE[L] || { ok: true, problem: '', passed: true, failures: [] }
  if (/ wave \d+ final$/.test(L)) return { ok: true, problem: '', head: head() }
  if (/ (stop|take up) clean$/.test(L)) { DIRTY = []; return { ok: true, problem: '', head: head() } }
  if (/ wave \d+ commits$/.test(L)) {
    var tid = L.split(' ')[0], from = parseInt(prompt.match(/\^c(\d+)/)[1])
    var cs = []
    for (var gi of rangeIndexes(prompt.match(/Ranges: (.*)/)[1].trim().split(' '), from)) {
      var entry = GIT[gi], bid = entry.split(' ').pop()
      var pb = planOf(tid).concat(FIXPLANBY[tid] || []).filter(function (b) { return b.id === bid })[0]
      cs.push({ hash: 'c' + gi, brief: BRIEFLINE[entry] !== undefined ? BRIEFLINE[entry] : bid, files: (FILES[entry] || (pb ? pb.bounds.files : [])).concat(SWEPT[entry] || []) })
    }
    return { ok: true, problem: '', commits: cs }
  }
  if (/ [BF]\d (gate|regate) checkout$/.test(L)) { CHECKOUTS.push(prompt.match(/worktree add --detach (\S+) (\S+)/)[1]); return { ok: true, problem: '', tools: TOOLS[L.split(' ')[0]] || DEFAULT_TOOLS } }
  if (/ [BF]\d (gate|regate) cleanup$/.test(L)) { var gd = prompt.match(/worktree remove --force (\S+)/)[1]; CHECKOUTS = CHECKOUTS.filter(function (d) { return d !== gd }); return { ok: true, problem: '' } }
  if (/ [BF]\d gate fixers$/.test(L)) return { ok: true, problem: '', changed: FIXED[L] || [] }
  if (/ [BF]\d gate fixer commit$/.test(L)) {
    var kept = prompt.match(/Commit these files: (.*)/)[1].trim().split(' ').filter(function (f) { return f && f !== 'none' })
    if (!kept.length || EMPTYPICK[L]) return { ok: true, problem: '', hash: '' }
    GIT.push(L); FILES[L] = kept
    return { ok: true, problem: '', hash: head() }
  }
  if (/ [BF]\d (gate|regate) \w+$/.test(L)) return (Array.isArray(GATE[L]) ? GATE[L].shift() : GATE[L]) || { ok: true, problem: '', passed: true, failures: [], changed: [] }
  if (/ wave 0 check$/.test(L)) return WAVE0[L.split(' ')[0]] || { ok: true, problem: '', builds: true, ran: 1, passed: [] }
  if (/ [BF]\d (recut )?derive$/.test(L)) { var dl = L.replace(/ derive$/, ''); return { ok: true, problem: '', callSites: DERIVED[dl] ? DERIVED[dl].callSites : [], goldenFiles: DERIVED[dl] ? DERIVED[dl].goldenFiles : [] } }
  if (/ (fix )?coverage( \d+)?$/.test(L)) return { ok: true, problem: '', uncovered: UNCOVERED[L.split(' ')[0]] || [], unknown: COVUNKNOWN[L.split(' ')[0]] || [] }
  if (/ measure setup$/.test(L)) return MEASURE[L.split(' ')[0]] || { ok: true, problem: '', contract: '', folders: [], command: '' }
  if (/ measure run$/.test(L)) return MEASURERUN[L] || { ok: true, problem: '', summary: 'measured', stopped: false }
  if (/ plan$/.test(L)) { var id = L.split(' ')[0]; return { ok: true, problem: '', notes: CHOICES[L + ' notes'] || [], gaps: CHOICES[L + ' gaps'] || [], contradicts: CONTRA['plan ' + id] || [], decisions: DECS[L] || [], briefs: planOf(id) } }
  if (/ [BF]\d misfit recut$/.test(L)) return MISFIT[L] || { ok: true, problem: '', action: 'recut', reason: 'fake re-cut', brief: Object.assign({}, planOf(L.split(' ')[0]).filter(function (b) { return b.id === L.split(' ')[1] })[0], { brief: 'redo' }) }
  if (/ [BF]\d recut$/.test(L)) return RECUT[L] || { ok: true, problem: '', cut: false, reason: 'fake: no re-cut' }
  if (/ [BF]\d recut implement$/.test(L)) { GIT.push(L); return { ok: true, problem: '', commits: REPORTED[L] || [head()], departures: [], choices: [], contradicts: [], decisions: DECS[L] || [], contractWrong: L in CWRONG, contractWrongWhy: CWRONG[L] || CWTEXT[L] || '' } }
  if (/ [BF]\d restart$/.test(L)) {
    if (typeof CUT[L] === 'number') { for (var rk = 0; rk < CUT[L]; rk++) GIT.push(L); throw new Error('turn cap') }
    GIT.push(L)
    return { ok: true, problem: '', commits: REPORTED[L] || [head()], departures: [], choices: CHOICES[L] || [], contradicts: CONTRA[L] || [], decisions: DECS[L] || [], contractWrong: L in CWRONG, contractWrongWhy: CWRONG[L] || CWTEXT[L] || '' }
  }
  if (/ [BF]\d$/.test(L)) { INFLIGHT++; if (typeof CUT[L] === 'number') { for (var k = 0; k < CUT[L]; k++) GIT.push(L); INFLIGHT--; throw new Error('turn cap') } MAXINFLIGHT = Math.max(MAXINFLIGHT, INFLIGHT); await null; await null; INFLIGHT--; GIT.push(L); SWEPT[L] = DIRTY.splice(0); return { ok: true, problem: '', commits: REPORTED[L] || [head()], departures: [], choices: CHOICES[L] || [], contradicts: CONTRA[L] || [], decisions: DECS[L] || [], contractWrong: L in CWRONG, contractWrongWhy: CWRONG[L] || CWTEXT[L] || '' } }
  if (/ slow command \d+$/.test(L)) return { ok: true, problem: '', command: SLOWCMD[L] === undefined ? 'make slow' : SLOWCMD[L] }
  if (/ slow tests \d+$/.test(L)) return SLOW[L] || { ok: true, problem: '', summary: 'pass', passed: true, stopped: false }
  if (/ review brief \d+$/.test(L)) return { ok: true, problem: '', brief: 'REVIEW RANGES ' + prompt.match(/the ranges (.*?) in \//)[1] }
  if (/ review \d+$/.test(L)) {
    var ranges = prompt.match(/REVIEW RANGES ((?:c\d+\.\.(?:c\d+|HEAD) ?)+)/)[1].trim().split(' ')
    REVIEWED[L] = rangeIndexes(ranges).map(function (i) { return GIT[i] })
    if (CHOICES[L + ' result']) return CHOICES[L + ' result']
    return { ok: true, problem: '', verdict: 'ok', findings: CHOICES[L + ' findings'] || [], deferred: CHOICES[L + ' deferred'] || [] }
  }
  if (/ fix plan setup \d+$/.test(L)) return { ok: true, problem: '' }
  if (/ fix plan \d+$/.test(L)) {
    var ftid = L.split(' ')[0]
    var fl = prompt.split('- findings:\n')[1].split('\n').filter(function (x) { return /^ {2}- /.test(x) })
    var fb = FIXPLANS[L] || fl.map(function (f, i) { return { id: 'F' + (i + 1), wave: 1, title: 'fix ' + (i + 1), brief: f.slice(4), model: 'sonnet', test: 't', bounds: { symbols: [], helperFiles: [], packages: [], files: ['fx' + (i + 1)] } } })
    FIXPLANBY[ftid] = fb.map(function (b, i) { return Object.assign({}, b, { id: 'F' + (i + 1) }) })
    return { ok: true, problem: '', notes: CHOICES[L + ' notes'] || [], gaps: CHOICES[L + ' gaps'] || [], contradicts: CONTRA[L] || [], decisions: [], briefs: fb }
  }
  if (L === 'save finished') { FS.finished = true; return { ok: true, problem: '' } }
  return { ok: true, problem: '' }
}

function runOnce() { CALLS = []; REVIEWED = {}; return main(ARGS, agent, log) }
