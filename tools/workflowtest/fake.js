// A fake run for the build workflow. The world holds what `mason run` would:
// each task's status and briefs. Each agent is a stub chosen by its label,
// which does to the world what its prompt asks of it, so a test proves the
// script's own rules, not the agents' or the commands'. DOCS holds what the
// docs' agents answer: reads, the reports of each read in turn, and suite,
// whether the suite passes with the docs corrected.
var WORLD, DOCS, CALLS, EVENTS, REPLIES, INFLIGHT, MAXINFLIGHT, LOGS, HOLDS, LATE, HELD, WHEN

// spec of a task: id, status, blockedBy, briefs [{id, wave, model}], fixes,
// planFindings, findings, fails {brief: times}, misfit {brief: {flag, reason}},
// suite [passed, ...], slow [result, ...], stop {at: label part, reason, detail},
// refuses (what save-plan prints when it refuses the draft), fixed [briefs the
// planner saves in place of the draft's], changed [files the saved plan names
// that have changed], checked [briefs the planner's check leaves]
function task(id, spec) {
  var t = { task: id, status: 'waiting', blockedBy: [], briefs: [{ id: 'B1', wave: 1, model: 'sonnet' }], fixes: [], planFindings: [], findings: [], fails: {}, misfit: {}, suite: [], slow: [], tries: {}, done: {}, changed: [] }
  for (var k in spec || {}) t[k] = spec[k]
  return t
}

function setup(tasks, opts) {
  WORLD = { order: tasks.map(function (t) { return t.task }), tasks: {}, unwritten: !!(opts && opts.unwritten) }
  tasks.forEach(function (t) { WORLD.tasks[t.task] = t })
  DOCS = { reads: [], suite: true }
  CALLS = []; EVENTS = []; REPLIES = {}; LOGS = []; INFLIGHT = 0; MAXINFLIGHT = 0; HOLDS = {}; LATE = {}; HELD = []; WHEN = {}
}

// when changes the world as the event happens
function when(event, change) { WHEN[event] = change }

// hold keeps the agent of a key from answering until the event has happened
function hold(key, until) { HOLDS[key] = until }

// late keeps the answer of an agent that has done its work from reaching the
// script until the event has happened and the script has had time to act on it
function late(key, until) { LATE[key] = until }

function waitFor(event) {
  if (event && EVENTS.indexOf(event) < 0) return new Promise(function (go) { HELD.push({ until: event, go: go }) })
}

function happened(event) {
  EVENTS.push(event)
  if (WHEN[event]) WHEN[event]()
  HELD = HELD.filter(function (h) {
    if (h.until !== event) return true
    h.go()
    return false
  })
}

function briefOf(b) { return { id: b.id, wave: b.wave, title: 'do ' + b.id, model: b.model || 'sonnet' } }
function pending(t) {
  var briefs = t.status === 'planned' || t.status === 'building' ? t.briefs : t.status === 'in_review' ? t.fixes : []
  return briefs.filter(function (b) { return !t.done[b.id] })
}

// the first task that can go on, one being built before any other. `done` is
// taken to have finished.
function nextTask(done) {
  var status = function (id) { return id === done ? 'finished' : WORLD.tasks[id].status }
  var can = WORLD.order.filter(function (id) {
    return status(id) !== 'finished' && status(id) !== 'stopped' &&
      WORLD.tasks[id].blockedBy.every(function (b) { return status(b) === 'finished' })
  })
  var built = can.filter(function (id) { return status(id) === 'building' || status(id) === 'in_review' })
  return built[0] || can[0] || ''
}

// the task to plan while the next one is built: the one that would be next if
// that one finished, when it still has no plan
function aheadTask() {
  var current = nextTask()
  var then = current && nextTask(current)
  return then && ['waiting', 'planning'].indexOf(WORLD.tasks[then].status) >= 0 ? then : ''
}

// what `mason run start` printed
function started() {
  var tasks = WORLD.unwritten ? [] : WORLD.order.map(function (id) {
    var t = WORLD.tasks[id]
    return { task: id, status: t.status, remainingBriefs: pending(t).map(briefOf) }
  })
  return { id: 'R', prd: 'prd_x', product: 'p', productFolder: '/p', workspace: '/ws', worktree: '/wt', branch: 'R', baseCommit: 'c0', suite: WORLD.unwritten ? '' : 'make all', runFolder: '/runs/R', tasks: tasks, next: WORLD.unwritten ? '' : nextTask(), ahead: WORLD.unwritten ? '' : aheadTask() }
}

// the JSON a command of the prompt is fed, or undefined
function fed(prompt, step) {
  var m = prompt.match(new RegExp('mason run ' + step + ' [^\\n]*<<\'JSON\'\\n([\\s\\S]*?)\\nJSON'))
  return m ? JSON.parse(m[1]) : undefined
}

function stepOf(label, prompt) {
  if (label === 'mason') return 'commit-docs'
  if (label.indexOf('mason: ') !== 0) return ''
  var steps = ['stop-task', 'finish-task', 'check-wave', 'check-task', 'save-plan', 'begin-build']
  // status follows other steps' commands, so it is the step only when alone
  for (var i = 0; i < steps.length; i++) if (prompt.indexOf('mason run ' + steps[i] + ' ') >= 0) return steps[i]
  if (prompt.indexOf('mason run status ') >= 0) return 'status'
  return 'unknown'
}

var NOTHING = { planMisfit: { flag: false, reason: '' } }

async function agent(prompt, opts) {
  var label = opts.label
  var step = stepOf(label, prompt)
  var key = step ? (step + ' ' + label.slice(7)).trim() : label
  var call = { label: label, key: key, prompt: prompt, opts: opts }
  CALLS.push(call)
  happened('start ' + key)
  // REPLIES[key] are given in order instead of the stub's answer: null,
  // 'throw', an object, 'ok' for the stub's own, or 'lost' for a step that does
  // its work and gives no result
  var given = REPLIES[key] && REPLIES[key].length ? REPLIES[key].shift() : 'ok'
  if (given === 'throw') throw new Error('boom ' + key)
  if (given !== 'ok' && given !== 'lost') return given
  INFLIGHT++; MAXINFLIGHT = Math.max(MAXINFLIGHT, INFLIGHT)
  await null; await null
  await waitFor(HOLDS[key])
  INFLIGHT--
  happened('end ' + key)
  var result = answerOf(label, step, prompt)
  if (LATE[key]) {
    await waitFor(LATE[key])
    // the tests run without timers: turns of the queue stand for time
    for (var i = 0; i < 100; i++) await null
  }
  happened('answer ' + key)
  return given === 'lost' ? null : result
}

// begin-task: it takes a waiting task none of whose blockers is unfinished and
// not being built, and leaves a planning one as it is. It gives its refusal.
function beginTask(t) {
  if (t.status === 'planning') return ''
  var refused = 'cannot begin planning: task ' + t.task + ' is ' + t.status
  if (t.status !== 'waiting') return refused
  var free = t.blockedBy.every(function (b) { return ['finished', 'building', 'in_review'].indexOf(WORLD.tasks[b].status) >= 0 })
  if (!free) return refused + ' and blocked'
  t.status = 'planning'
  return ''
}

function answerOf(label, step, prompt) {
  var yes = { ok: true, problem: '' }
  var with_ = function (more) { for (var k in more) yes[k] = more[k]; return yes }
  var part = label.split(': ')[0]
  if (label === 'write tasks') { WORLD.unwritten = false; return with_({ next: nextTask(), suite: 'make all' }) }
  if (label === 'read docs' || label === 'read corrections') return with_({ seen: 'a flag is gone', notes: '', reports: DOCS.reads.shift() || [] })
  if (label.indexOf('correct ') === 0) return with_({ left: '' })
  if (step === 'commit-docs') return with_({ suitePassed: DOCS.suite })
  var rest = label.slice(part.length + 2).split('/')
  var t = WORLD.tasks[rest[0]]
  // a planner's draft begins its task before anything else
  if (part === 'plan') {
    var no = beginTask(t)
    if (no) return { ok: false, problem: no }
  }
  if (t.stop && t.stop.at === part) return { ok: false, problem: '', stop: { reason: t.stop.reason, detail: t.stop.detail }, briefs: [] }
  if (part === 'plan') return yes
  if (part === 'review plan') return with_({ findings: t.planFindings })
  if (part === 'fix plan') { t.status = 'planned'; t.done = {}; t.briefs = t.fixed || t.briefs; return with_({ briefs: t.briefs.map(briefOf) }) }
  if (part === 'check plan') { t.changed = []; t.briefs = t.checked || t.briefs; return with_({ briefs: t.briefs.map(briefOf) }) }
  if (part === 'build') return with_({ planMisfit: t.misfit[rest[1]] || NOTHING.planMisfit })
  if (part === 'repair') return yes
  if (part === 'review code') return with_({ findings: t.findings })
  if (part === 'plan fixes') return with_({ briefs: t.fixes.map(briefOf) })
  if (step === 'save-plan') {
    var refused = ''
    if (t.status !== 'planning') refused = 'cannot save a plan: task ' + t.task + ' is ' + t.status
    else if (t.refuses) refused = t.refuses
    else { t.status = 'planned'; t.done = {} }
    return with_({ status: t.status, briefs: pending(t).map(briefOf), refused: refused })
  }
  if (step === 'begin-build') {
    if (t.status === 'planned' && !t.changed.length) t.status = 'building'
    return with_({ status: t.status, briefs: pending(t).map(briefOf), changed: t.status === 'planned' ? t.changed : [], ahead: aheadTask() })
  }
  if (step === 'status') return with_({ next: nextTask(), ahead: aheadTask() })
  if (step === 'check-wave') {
    var left = pending(t)
    var wave = Math.min.apply(null, left.map(function (b) { return b.wave }))
    var asked = prompt.match(/--wave (\d+) --try (\d+)/)
    if (!asked) throw new Error('check-wave with no --wave and --try: ' + prompt)
    left.filter(function (b) { return b.wave === wave && wave === +asked[1] && (t.tries[b.id] || 0) < +asked[2] }).forEach(function (b) {
      t.tries[b.id] = (t.tries[b.id] || 0) + 1
      var fails = t.fails[b.id] > 0
      if (fails) t.fails[b.id]--
      if (!fails || t.tries[b.id] >= 2) t.done[b.id] = true
    })
    var remaining = pending(t).map(function (b) { return b.id })
    if (t.status === 'building' && !remaining.length) t.status = 'in_review'
    return with_({ remaining: remaining })
  }
  if (step === 'check-task') {
    t.status = 'in_review'
    var passed = t.suite.length ? t.suite.shift() : true
    return with_({ suitePassed: passed, slow: passed && t.slow.length ? t.slow.shift() : 'none' })
  }
  if (step === 'finish-task') {
    t.status = 'finished'
    t.review = fed(prompt, 'save-review') || t.review
    t.open = fed(prompt, 'finish-task') || []
    return with_({ status: t.status, next: nextTask(), ahead: aheadTask() })
  }
  if (step === 'stop-task') {
    if (prompt.indexOf('mason run begin-task ') >= 0) beginTask(t)
    if (['planning', 'planned', 'building', 'in_review'].indexOf(t.status) >= 0) {
      t.status = 'stopped'
      t.reason = prompt.match(/--reason (\S+)/)[1]
      t.detail = prompt.match(/--detail '([\s\S]*?)' < \/dev\/null\nmason run status/)[1].split("'\\''").join("'")
    }
    return with_({ status: t.status, next: nextTask(), ahead: aheadTask() })
  }
  throw new Error('no stub for ' + label)
}

function runScript() { return main({ run: started(), pluginRoot: '/pl' }, agent, function (m) { LOGS.push(m) }) }
