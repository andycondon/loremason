export const meta = {
  name: 'foreman-build',
  description: 'Build a product from an accepted PRD: write and accept its tasks, then plan, build, test, review and fix each task in build order',
  phases: [
    { title: 'Write tasks', detail: 'split the PRD into tasks in build order, draft, review and accept them, save the symbol table' },
    { title: 'Build', detail: 'per task: plan, waves, then up to three rounds of slow tests, review and fix briefs' },
  ],
}

const I = args
const ACTOR = 'run:' + I.runID
const SKILL = (name) => `${I.pluginRoot}/skills/${name}/SKILL.md`

const HEAD = (stageFolder) => `Run context:
- PRD: ${I.prd}
- product: ${I.product}, its folder ${I.productFolder}
- worktree: ${I.worktree}, on branch ${I.branch}: the run's one worktree and branch; every task reads, builds and commits there, in build order, never in the product folder
- workspace: ${I.workspace}
- run: ${I.runID}, its folder ${I.runFolder}
- base commit: ${I.baseCommit}
- stage folder: ${stageFolder}
Run mason with LOREMASON_WORKSPACE=${I.workspace}. The run asks the person nothing.`

const OK = { ok: { type: 'boolean' }, problem: { type: 'string' } }
const obj = (props, required) => ({ type: 'object', properties: { ...OK, ...props }, required: ['ok', 'problem', ...(required || [])] })
const STR = { type: 'string' }
const STRS = { type: 'array', items: STR }
// the turn cap of each agent the build runs and the round at which its definition tells it to stop and report; the run's result lists them. Run steps (the build's own bookkeeping) have no cap.
const TURN_CAPS = { 'foreman:implementer': { maxTurns: 40, warnAt: 30 }, 'foreman:planner': { maxTurns: 40, warnAt: 30 }, 'foreman:pre-planner': { maxTurns: 30, warnAt: 22 }, 'foreman:task-drafter': { maxTurns: 30, warnAt: 22 }, 'foreman:task-reviewer': { maxTurns: 30, warnAt: 22 }, 'foreman:change-contract-drafter': { maxTurns: 50, warnAt: 38 } }
// the model each agent's definition names, for the run log's cost when a call names none
const AGENT_MODELS = { 'foreman:pre-planner': 'opus', 'foreman:task-drafter': 'sonnet', 'foreman:task-reviewer': 'opus', 'foreman:planner': 'opus', 'foreman:implementer': 'sonnet', 'foreman:change-contract-drafter': 'opus' }
// the run log: one line for each brief, planning agent, contract drafter, change contract sent back and review round of its revision, write-tasks stage and task, each added as it happens and appended to the run folder's run-log.jsonl at the next flush
const RUN_LOG = []
// LABELS maps a brief or planner line to the labels of the agents whose turns and tokens it carries; readUsage fills them in at the end of each pass
const LABELS = new Map()
const logLine = (line, labels) => {
  const l = { run: I.runID, ...line }
  RUN_LOG.push(l)
  if (labels) LABELS.set(l, labels)
}
// this pass's start (UTC, ISO 8601), in the label of the step that reads the pass's usage, so the host's folder for the pass is the one whose journal names that label. The skill passes it in: a workflow script can't read the clock.
const PASS = String(I.passStartedAt || '')
let USAGE_READS = 0
let AGENT_CALLS = 0
// a brief's bounds: symbols each with one operation, files for new unexported helpers, the folders of each package it moves, source and destination, and the files it may change
const BOUNDS = { type: 'object', properties: { symbols: { type: 'array', items: { type: 'object', properties: { name: STR, op: STR }, required: ['name', 'op'] } }, helperFiles: STRS, packages: STRS, files: STRS }, required: ['symbols', 'helperFiles', 'packages', 'files'] }
// one brief of a plan
const BRIEF = { type: 'object', properties: { id: STR, wave: { type: 'number' }, title: STR, brief: STR, model: STR, test: STR, bounds: BOUNDS }, required: ['id', 'wave', 'title', 'brief', 'test', 'bounds'] }
const OPS = ['add', 'change body', 'change signature', 'remove']
// a task or change contract review's finding in a run: its text; low, true when it is low severity; fix, the exact text to paste in, naming the text it replaces (empty when none can be given); why, why no fix can be given (empty when one is); needsDecision, true when its fix needs a decision only the person makes; contradicts, the IDs of the accepted decisions or requirements its fix goes against
const FINDING = { type: 'object', properties: { text: STR, low: { type: 'boolean' }, fix: STR, why: STR, needsDecision: { type: 'boolean' }, contradicts: STRS }, required: ['text', 'low', 'fix', 'why', 'needsDecision', 'contradicts'] }
// the states of a change contract's revision, in order: sent, the contract went back to its drafter with the report; drafted, the drafter returned the revision; accepted, its review passed and the run accepted it; replanned, the planner re-planned the briefs it affects
const REVISION_STATE = { sent: 'sent', drafted: 'drafted', accepted: 'accepted', replanned: 'replanned' }
// what the run folder holds for a brief that was implemented but not passed, one that failed, and a brief of a saved fix plan or re-plan
const SAVED_IMPLEMENTED = { type: 'object', properties: { id: STR, waveStart: STR, result: { type: 'object' } }, required: ['id', 'waveStart', 'result'] }
const SAVED_FAILED = { type: 'object', properties: { id: STR, waveStart: STR, restarts: { type: 'number' }, recuts: { type: 'number' }, problem: STR, gate: { type: 'array', items: { type: 'object' } }, commits: STRS, result: { type: ['object', 'null'] } }, required: ['id', 'waveStart', 'restarts', 'problem', 'gate', 'commits'] }
const SAVED_BRIEF = { type: 'object', properties: { ...BRIEF.properties, derived: { type: 'object', properties: { callSites: STRS, goldenFiles: STRS } }, inline: { type: 'boolean' } }, required: BRIEF.required }

const S = {
  step: obj({}),
  outlines: obj({
    initiative: STR,
    outlines: { type: 'array', items: { type: 'object', properties: { title: STR, delivers: STR, requirements: STRS, dependsOn: STRS }, required: ['title', 'delivers', 'requirements'] } },
  }, ['initiative', 'outlines']),
  draft: obj({ task: STR, decisions: STRS, contradicts: STRS, left: STRS }, ['task', 'decisions', 'contradicts']),
  taskReview: obj({ verdict: STR, findings: { type: 'array', items: FINDING }, block: STR, blockDetail: STR }, ['verdict', 'findings', 'block', 'blockDetail']),
  accept: obj({ accepted: { type: 'boolean' } }, ['accepted']),
  finish: obj({ tasks: STRS, symbolsCommand: STR }, ['tasks', 'symbolsCommand']),
  fresh: obj({ taskStart: STR, trailer: STR, contract: STR }, ['taskStart', 'trailer', 'contract']),
  coverage: obj({ uncovered: STRS, unknown: { type: 'array', items: { type: 'object', properties: { id: STR, why: STR }, required: ['id', 'why'] } } }, ['uncovered', 'unknown']),
  derive: obj({ callSites: STRS, goldenFiles: STRS }, ['callSites', 'goldenFiles']),
  // a planner's plan, fix plan or revision re-plan: notes, what it wants the run to know; gaps, the findings or criteria it couldn't cut into a brief
  plan: obj({
    briefs: { type: 'array', items: BRIEF },
    notes: STRS,
    gaps: STRS,
    decisions: STRS,
    contradicts: STRS,
  }, ['briefs', 'notes', 'gaps']),
  // the planner's one re-cut of a brief that failed after its restart: cut says whether it made a brief that should pass
  recut: obj({ cut: { type: 'boolean' }, reason: STR, brief: BRIEF }, ['cut', 'reason']),
  // the planner's answer to a 'contract wrong' report: the action it takes ('recut' with a brief that fits the contract, or 'revise' when no brief can and the contract itself needs revising), why, and the re-cut brief
  misfit: obj({ action: STR, reason: STR, brief: BRIEF }, ['action', 'reason']),
  impl: obj({ commits: STRS, departures: STRS, choices: STRS, decisions: STRS, contradicts: STRS, contractWrong: { type: 'boolean' }, contractWrongWhy: STR }, ['commits', 'departures', 'choices', 'contractWrong']),
  gateCheckout: obj({ tools: { type: 'array', items: { type: 'object', properties: { name: STR, role: STR, command: STR }, required: ['name', 'role', 'command'] } } }, ['tools']),
  apiStep: obj({ passed: { type: 'boolean' }, failures: { type: 'array', items: { type: 'object', properties: { files: STRS, text: STR }, required: ['files', 'text'] } }, changed: { type: 'array', items: { type: 'object', properties: { name: STR, file: STR, how: STR }, required: ['name', 'file', 'how'] } } }, ['passed', 'failures', 'changed']),
  gateStep: obj({ passed: { type: 'boolean' }, failures: { type: 'array', items: { type: 'object', properties: { files: STRS, text: STR }, required: ['files', 'text'] } } }, ['passed', 'failures']),
  suite: obj({ passed: { type: 'boolean' }, failures: { type: 'array', items: { type: 'object', properties: { files: STRS, text: STR }, required: ['files', 'text'] } } }, ['passed', 'failures']),
  slow: obj({ summary: STR, passed: { type: 'boolean' }, stopped: { type: 'boolean' } }, ['summary', 'passed', 'stopped']),
  slowCommand: obj({ command: STR }, ['command']),
  measure: obj({ contract: STR, folders: STRS, command: STR }, ['contract', 'folders', 'command']),
  measureRun: obj({ summary: STR, stopped: { type: 'boolean' } }, ['summary', 'stopped']),
  reviewBrief: obj({ brief: STR }, ['brief']),
  review: obj({ verdict: STR, findings: STRS, deferred: STRS }, ['verdict', 'findings', 'deferred']),
  contractState: obj({ state: STR, plan: STR, priorRounds: { type: 'number' }, lastReport: STR, lastRound: { type: ['object', 'null'], properties: { verdict: STR, findings: { type: 'array', items: FINDING }, report: STR, fixed: { type: 'boolean' } }, required: ['verdict', 'findings', 'report', 'fixed'] } }, ['state', 'plan', 'priorRounds', 'lastReport']),
  contractDraft: obj({ noSymbols: { type: 'boolean' }, plan: STR, decisions: STRS, contradicts: STRS, left: STRS }, ['noSymbols', 'plan', 'decisions', 'contradicts']),
  taskCheck: obj({ status: STR, namesProduct: { type: 'boolean' } }, ['status', 'namesProduct']),
  recheck: obj({ holds: { type: 'boolean' }, why: STR }, ['holds', 'why']),
  precheck: obj({ passed: { type: 'boolean' }, report: STR }, ['passed', 'report']),
  resume: obj({
    writeTasks: { type: 'object', properties: { saved: { type: 'boolean' }, tasksSaved: { type: 'boolean' }, tasks: STRS, dependsOn: { type: 'object' }, blocked: { type: 'array', items: { type: 'object' } }, decisions: { type: 'array', items: { type: 'object' } }, logged: { type: 'boolean' }, symbolsCommand: STR }, required: ['saved', 'tasksSaved', 'tasks', 'symbolsCommand'] },
    head: STR,
    tasks: { type: 'array', items: { type: 'object', properties: { id: STR, spans: { type: 'array', items: obj({ from: STR, to: STR }, ['from', 'to']) }, block: { type: 'object' }, saved: STRS, taskStart: STR, trailer: STR, contract: STR, measure: { type: ['object', 'null'] }, briefs: { type: 'array', items: { type: 'object', properties: { id: STR, wave: { type: 'number' }, title: STR, model: STR, test: STR, bounds: BOUNDS, derived: { type: 'object', properties: { callSites: STRS, goldenFiles: STRS } } }, required: ['id', 'wave', 'title', 'model', 'test', 'bounds'] } }, passed: STRS, implemented: { type: 'array', items: SAVED_IMPLEMENTED }, failed: { type: 'array', items: SAVED_FAILED }, contractWrong: { type: 'number' }, contractActions: STRS, revision: { type: ['object', 'null'], properties: { plan: STR, round: { type: 'number' }, id: STR, report: STR, why: STR, state: { type: 'string', enum: Object.values(REVISION_STATE) }, redrafted: { type: 'boolean' }, briefs: { type: 'array', items: SAVED_BRIEF }, passed: STRS, implemented: { type: 'array', items: SAVED_IMPLEMENTED }, failed: { type: 'array', items: SAVED_FAILED } }, required: ['plan', 'round', 'id', 'report', 'why', 'state', 'briefs', 'passed', 'implemented', 'failed'] }, rounds: { type: 'array', items: { type: 'object', properties: { n: { type: 'number' }, saved: STRS, slow: { type: ['object', 'null'] }, review: { type: ['object', 'null'] }, fixPlan: { type: 'array', items: SAVED_BRIEF }, fixWaves: { type: 'object', properties: { passed: STRS, implemented: { type: 'array', items: { type: 'object' } }, failed: { type: 'array', items: { type: 'object' } } }, required: ['passed', 'implemented', 'failed'] } }, required: ['n', 'saved', 'fixWaves'] } } }, required: ['id', 'saved', 'taskStart', 'trailer', 'contract', 'briefs', 'passed', 'rounds'] } },
  }, ['writeTasks', 'tasks']),
  readDecisions: obj({ decisions: { type: 'array', items: { type: 'object', properties: { id: STR, task: STR, title: STR, status: STR, options: STRS, against: STRS }, required: ['id', 'task', 'title', 'status', 'options', 'against'] } }, requirements: STRS }, ['decisions', 'requirements']),
  readAcceptances: obj({ acceptances: { type: 'array', items: { type: 'object', properties: { id: STR, type: STR, title: STR }, required: ['id', 'type', 'title'] } } }, ['acceptances']),
  contractBrief: obj({ brief: STR }, ['brief']),
  contractReview: obj({ verdict: STR, report: STR, block: STR, blockDetail: STR, findings: { type: 'array', items: FINDING } }, ['verdict', 'report', 'block', 'blockDetail', 'findings']),
}

async function A(prompt, opts) {
  AGENT_CALLS++
  try { return await agent(prompt, opts) } catch (e) { log(`${opts && opts.label}: agent failed: ${e.message}`); return { ok: false, agentFailed: true, problem: `agent failed: ${e.message}` } }
}
// whether an agent's failure names its turn cap
const hitCap = (r) => !!(r && !r.ok && /turn cap|max.?turns/i.test(String(r.problem || '')))

// quote a string for sh
const shq = (x) => "'" + String(x).split("'").join("'\\''") + "'"

// A run step: a plain agent that runs commands.
function step(label, phase, prompt, schema) {
  return A(prompt, { label, phase, schema: schema || S.step, model: 'sonnet', effort: 'low' })
}

// exactly tells a run step to run one command the workflow wrote, so it makes up no commands of its own (a made-up command can stop a run on a permission prompt)
const exactly = (command) => `Run this one command with Bash, exactly as written, changing nothing in it, and run no other command. Return ok true when it exits 0; otherwise return ok false with its output in problem.\n\n${command}`
// record writes a stage's input.json and output.json; stage agents can't write, so a run step does, with one command: jq checks and pretty-prints each JSON as it writes it.
function record(stageFolder, input, output, phase) {
  const put = (name, v) => `printf '%s' ${shq(JSON.stringify(v === undefined ? null : v))} | jq . > ${shq(stageFolder + '/' + name)}`
  return step('record ' + stageFolder.split('/').slice(-2).join('/'), phase,
    `${HEAD(stageFolder)}\n\n${exactly(`mkdir -p ${shq(stageFolder)} && ${put('input.json', input)} && ${put('output.json', output)}`)}`)
}

const good = (r) => r && r.ok

// what an implementer's report says doesn't fit in the change contract, when its flag is set; empty when it isn't, whatever text the report holds
const contractWrongOf = (r) => (r && r.contractWrong === true ? String(r.contractWrongWhy || '').trim() || 'no reason given' : '')

// The run log is appended to run-log.jsonl as the run goes: flushLog appends the lines made since the last flush, so a host stop loses at most the work since the last flush. A re-run adds its own lines after the earlier ones. Only readLog reads the file back.
let LOG_SAVED = 0
let FLUSHING = Promise.resolve()
async function flushNow() {
  const pending = RUN_LOG.slice(LOG_SAVED)
  if (!pending.length) return
  const r = await step('save run log', 'Build',
    `${HEAD(I.runFolder)}\n\n${exactly(`printf '%s\\n' ${pending.map((l) => shq(JSON.stringify(l))).join(' ')} >> ${shq(I.runFolder + '/run-log.jsonl')}`)}`)
  if (good(r)) { LOG_SAVED += pending.length; return }
  log('save run log: could not save the log; the unsaved lines are kept and tried again')
}
// flushLog appends the unsaved lines; flushes run one at a time, in order.
function flushLog() {
  FLUSHING = FLUSHING.then(() => flushNow())
  return FLUSHING
}
// readLog flushes, then reads the whole file back (all passes); the lines it could not save are added after them. When the read fails it falls back to this pass's lines, marked partial. It runs before each review brief, for the drift, and once for the end-of-run list.
async function readLog() {
  await flushLog()
  const r = await step('read run log', 'Build',
    `${HEAD(I.runFolder)}\n\nRead every line of ${I.runFolder}/run-log.jsonl with jq -c . and return them parsed, in file order, in lines; return no lines when the file is absent. Change nothing.`,
    obj({ lines: { type: 'array', items: { type: 'object' } } }, ['lines']))
  const unsaved = RUN_LOG.slice(LOG_SAVED)
  if (good(r) && Array.isArray(r.lines)) return [...r.lines, ...unsaved]
  log('read run log failed: the lines read back are this pass\'s only')
  return Object.assign([...RUN_LOG], { partial: true })
}

// the last line for each key (kind, task, round, id, what): a line a later pass wrote again replaces the earlier one
function latest(lines) {
  const m = new Map()
  for (const l of lines) {
    const k = [l.kind, l.task, l.round, l.id, l.what].join('|')
    m.delete(k)
    m.set(k, l)
  }
  return [...m.values()]
}
// a task's line merged across the run's passes: decisions and contradictions are the union, rounds are joined by number (a later pass's round replaces the same number), every other field comes from the latest line
function mergeTasks(lines) {
  const by = new Map()
  for (const l of lines.filter((x) => x.kind === 'task')) {
    const e = by.get(l.task)
    if (!e) { by.set(l.task, { ...l, rounds: [...(l.rounds || [])] }); continue }
    const rounds = [...e.rounds.filter((r) => !(l.rounds || []).some((q) => q.n === r.n)), ...(l.rounds || [])].sort((a, b) => a.n - b.n)
    by.set(l.task, { ...e, ...l, rounds, decisions: [...new Set([...(e.decisions || []), ...(l.decisions || [])])], contradicts: [...new Set([...(e.contradicts || []), ...(l.contradicts || [])])] })
  }
  return [...by.values()]
}
// the log as the list reads it: the latest of each other line, and one merged line for each task
const viewOf = (lines) => [...latest(lines.filter((l) => l.kind !== 'task')), ...mergeTasks(lines)]
// a brief whose distinct files outside its bounds, other wave briefs' files included, number more than this has its plan marked off; the threshold starts at more than 2 and is retuned from the run logs
const STRAYS_OVER = 2
// the classes of a block, typed when the block is made
const BLOCK_CLASSES = ['not accepted', 'names no product', 'depends on blocked task', 'held back by a stopped task', 'contradicts', 'trace', 'scope', 'public interface', 'review not settled', 'examples do not build', 'unbuildable', 'contract broken', 'full test suite fails', 'findings still open', 'other']
// the scorecard: brief and round counts from the run log, blocked tasks by the class each block was typed with
function scorecard(lines, counts, blocks) {
  const ls = viewOf(lines)
  const briefs = ls.filter((l) => l.kind === 'brief')
  const firstTry = briefs.filter((l) => l.ended === 'gate passed' && l.restarts === 0 && l.recuts === 0).length
  const byReason = []
  for (const b of blocks || []) {
    const c = b.class || 'other'
    const e = byReason.find((x) => x.reason === c)
    if (e) e.count++
    else byReason.push({ reason: c, count: 1 })
  }
  return {
    briefs: briefs.length,
    firstTry,
    firstTryShare: `${firstTry} of ${briefs.length}`,
    roundsPerTask: ls.filter((l) => l.kind === 'task').map((l) => ({ task: l.task, rounds: (l.rounds || []).length })),
    blockedByReason: byReason,
    decisionsRecorded: (counts && counts.decisions) || 0,
    requirementsUnclear: (counts && counts.unclear) || 0,
    turnsPerBrief: turnsPerBrief(briefs),
    plannerShare: plannerShare(ls),
  }
}
// the median and longest turns of the briefs whose turns were read, and how many briefs have none
function turnsPerBrief(briefs) {
  const known = briefs.filter((l) => typeof l.turns === 'number')
  if (!known.length) return { available: false, notAvailable: briefs.length }
  const ts = known.map((l) => l.turns).sort((a, b) => a - b)
  const mid = Math.floor(ts.length / 2)
  const longest = known.reduce((a, l) => (l.turns > a.turns ? l : a))
  return { available: true, median: ts.length % 2 ? ts[mid] : (ts[mid - 1] + ts[mid]) / 2, longest: longest.turns, longestTask: longest.task, longestBrief: longest.id, notAvailable: briefs.length - known.length }
}
// the planners' output tokens as a share of the output tokens of every pass whose usage was read
function plannerShare(ls) {
  const out = (l) => (l.tokens && typeof l.tokens.output === 'number' ? l.tokens.output : 0)
  const total = ls.filter((l) => l.kind === 'usage').reduce((a, l) => a + out(l), 0)
  if (!total) return { available: false }
  const planner = ls.filter((l) => l.kind === 'planner' || l.kind === 'contract-drafter').reduce((a, l) => a + out(l), 0)
  return { available: true, planner, total, percent: Math.round((planner * 1000) / total) / 10 }
}
const turnsText = (t) => (t.available ? `median ${t.median}, longest ${t.longest} (${t.longestTask} ${t.longestBrief})${t.notAvailable ? `, not available for ${t.notAvailable}` : ''}` : 'not available')
const shareText = (p) => (p.available ? `${p.percent}% (${p.planner} of ${p.total})` : 'not available')
// the briefs whose distinct files outside their bounds, other wave briefs' files included, number more than STRAYS_OVER; symbol drift and commits with no Brief line aren't counted
const plansOff = (lines) => {
  const files = (l) => (l.drift && l.drift.files) || l.acceptedStrays || []
  return latest(lines).filter((l) => l.kind === 'brief' && files(l).length > STRAYS_OVER).map((l) => ({ task: l.task, round: l.round, id: l.id, strays: files(l) }))
}

// the exported symbols a brief changed beyond its bounds, from the api step's changed list (each {name, file, how}, how being 'added', 'removed' or 'signature'), in the files it touched: one its bounds don't name (op ''), and one they name whose change doesn't match its operation (added needs add, removed needs remove, signature needs change signature; change body allows none); a change in a folder its bounds' packages name (both folders of a move are listed, source and destination), or a folder below one, is not drift
function symbolDrift(symbols, packages, changed, touched) {
  const want = { added: 'add', removed: 'remove', signature: 'change signature' }
  const out = []
  for (const c of changed) {
    if (!touched.includes(c.file)) continue
    if ((packages || []).some((p) => c.file.startsWith(p.replace(/\/$/, '') + '/'))) continue
    const y = symbols.find((s) => c.name === s.name || c.name.endsWith('/' + s.name))
    if (!y) out.push({ name: c.name, file: c.file, how: c.how || '', op: '' })
    else if (want[c.how] !== y.op) out.push({ name: c.name, file: c.file, how: c.how || '', op: y.op })
  }
  return out
}

// a brief's drift in files and commits: each distinct file its commits touch outside its files (other briefs' included, sorted), those another brief of its wave owns with that brief's id (others: [{id, files}]), and the hashes of its commits with no Brief line, assigned to it or listed against it (loose)
function fileDrift(mine, others, loose) {
  const files = [...new Set(mine.flatMap((c) => c.outside || []))].sort()
  const othersFiles = files.flatMap((f) => {
    const o = others.find((x) => x.files.includes(f))
    return o ? [{ file: f, brief: o.id }] : []
  })
  const noBriefLine = [...mine.filter((c) => c.stray).map((c) => c.hash), ...(loose || [])]
  return { files, othersFiles, noBriefLine }
}

// a brief's drift as phrases, none when it has none: d is the drift on its run log line {files, othersFiles, noBriefLine, symbols, symbolsNotChecked}
function driftItems(d) {
  const x = { files: [], othersFiles: [], noBriefLine: [], symbols: [], symbolsNotChecked: '', ...(d || {}) }
  const theirs = x.othersFiles.map((o) => o.file)
  const items = []
  const outside = x.files.filter((f) => !theirs.includes(f))
  if (outside.length) items.push(`files outside its bounds: ${outside.join(', ')}`)
  if (x.othersFiles.length) items.push(`files another brief of its wave owns: ${x.othersFiles.map((o) => `${o.file} (${o.brief})`).join(', ')}`)
  if (x.noBriefLine.length) items.push(`commits with no Brief line: ${x.noBriefLine.join(', ')}`)
  if (x.symbols.length) items.push(`exported symbols changed beyond its bounds: ${x.symbols.map((y) => `${y.name} (${y.file}; ${y.how || 'changed'}; ${y.op ? `its bounds give '${y.op}'` : "its bounds don't name it"})`).join(', ')}`)
  if (x.symbolsNotChecked) items.push(`symbols not checked: ${x.symbolsNotChecked}`)
  return items
}

// the drift on each of a task's brief lines in the run log, the latest line of each brief, fix briefs' included, as lines for the reviewer: each brief with where it ran (waves or fix round), whether it is a change contract revision's line, how it ended when that wasn't 'gate passed', its commits and its drift
function driftText(lines, task) {
  const rows = latest(lines).filter((l) => l.kind === 'brief' && l.task === task).map((l) => {
    const items = driftItems(l.drift || { files: l.acceptedStrays || [] })
    const where = `${l.round ? `fix round ${l.round}` : 'waves'}${l.revision ? ', change contract revision' : ''}${l.ended && l.ended !== 'gate passed' ? `; ended: ${l.ended}` : ''}`
    return `- brief ${l.id} (${where}; commits ${(l.commits || []).join(', ') || 'none'}): ${items.length ? items.join('; ') : 'no drift'}`
  })
  return rows.length ? rows.join('\n') : '- no brief lines'
}
// the reviewer's prompt: the review brief, then each brief's drift from the run log, added by the workflow so it never depends on the brief's writer
const reviewerPrompt = (brief, drift) => `${brief}\n\n## Each brief's drift\n\nWhat each brief changed outside its bounds, from its line in the run log, beside its commits in the change; judge whether each was right:\n${drift}`
// the low-severity findings left open: those each settled task or change contract review in the run left, then every deferred finding of every task's code review rounds
const leftForNextBuild = (lines) => [
  ...latest(lines).filter((l) => l.kind === 'review-settled').flatMap((l) => (l.left || []).map((finding) => ({ task: l.task, where: `${l.what}, round ${l.n}`, finding }))),
  ...mergeTasks(lines).flatMap((l) => (l.rounds || []).flatMap((r) => (r.deferred || []).map((finding) => ({ task: l.task, where: `round ${r.n}`, finding })))),
]
// a requirement is marked unclear when more than this many of the run's decisions bear on it, or when any decision contradicts it; the threshold is a starting one, retuned from the run logs
const UNCLEAR_OVER = 2
// each requirement with more than UNCLEAR_OVER decisions that bear on it, or contradicted: { requirement, against, contradicted }
function unclear(decisions, contradicted) {
  const ids = [...new Set([...decisions.flatMap((d) => d.against || []), ...(contradicted || [])])]
  return ids.map((r) => ({ requirement: r, against: decisions.filter((d) => (d.against || []).includes(r)).length, contradicted: (contradicted || []).includes(r) }))
    .filter((u) => u.against > UNCLEAR_OVER || u.contradicted)
}
// the run's decision IDs grouped by task, from every write-tasks and task line of every pass
function decisionIdsByTask(lines) {
  const by = new Map()
  const add = (task, ids) => { if (!by.has(task)) by.set(task, new Set()); for (const i of ids || []) by.get(task).add(i) }
  for (const l of lines) {
    if (l.kind === 'write-tasks') for (const d of l.decisions || []) add(d.task, d.ids)
    else if (['task', 'planner', 'brief', 'contract-drafter'].includes(l.kind)) add(l.task, l.decisions)
  }
  return [...by.entries()].map(([task, ids]) => ({ task, ids: [...ids] })).filter((e) => e.ids.length)
}
// every ID any line of any pass names in contradicts
const contradictedIds = (lines) => [...new Set(lines.flatMap((l) => (Array.isArray(l.contradicts) ? l.contradicts : [])))]
// the tasks and change contracts the run may have accepted: the write-tasks lines' accepted tasks and every task line's contract, with those the saved state names
const acceptanceCandidates = (lines, known) => [...new Set([...(known || []), ...lines.flatMap((l) => l.kind === 'write-tasks' ? (l.tasks || []) : l.kind === 'task' && l.contract ? [l.contract] : [])])]
const decisionItems = (decisions) => {
  const tasks = [...new Set(decisions.map((d) => d.task))]
  return tasks.flatMap((t) => [`### ${t}`, ...decisions.filter((d) => d.task === t).flatMap((d) => [`- ${d.id}: ${d.title} (${d.status})`, ...(d.options || []).map((o) => `  - ${o}`)])])
}
// what the run can't measure, listed so the scorecard's gaps are not silent
const KNOWN_LIMITS = [
  '- Turns and tokens are read from the host\'s agent transcripts at the end of each pass. A pass the host stopped before its end records none, and an agent whose transcript can\'t be found or read shows not available.',
  '- When a re-run redoes a plan, the earlier pass\'s planner tokens stay in the run\'s total but leave the planner\'s share.',
]
// the end-of-run list, as Markdown: the scorecard first, then each part, an empty part showing None.
function endOfRunList(lines, blocks, extra) {
  const sc = scorecard(lines, { decisions: ((extra && extra.decisions) || []).length, unclear: ((extra && extra.unclear) || []).length }, blocks)
  const section = (name, items) => `## ${name}\n\n${items.length ? items.join('\n') : 'None.'}\n`
  const ex = { decisions: [], acceptances: [], unclear: [], ...(extra || {}) }
  const scoreItems = [
    `- Briefs: ${sc.briefs}`,
    `- Passed the gate on the first try: ${sc.firstTryShare}`,
    `- Review and fix rounds per task: ${sc.roundsPerTask.length ? sc.roundsPerTask.map((t) => `${t.task} ${t.rounds}`).join(', ') : 'none'}`,
    `- Blocked tasks by reason: ${sc.blockedByReason.length ? sc.blockedByReason.map((b) => `${b.reason} ${b.count}`).join(', ') : 'none'}`,
    `- Decisions recorded: ${sc.decisionsRecorded}`,
    `- Requirements marked unclear: ${sc.requirementsUnclear}`,
    `- Turns per brief: ${turnsText(sc.turnsPerBrief)}`,
    `- Planner share of output tokens: ${shareText(sc.plannerShare)}`,
  ]
  const blockItems = (blocks || []).flatMap((b) => [`- ${b.task}: ${b.reason} (last review verdict: ${b.lastVerdict || 'none'})`, ...(b.openFindings || []).map((f) => `  - ${f}`)])
  return [
    `# End of run ${I.runID}\n`,
    section('Scorecard', scoreItems),
    section('Known limits', KNOWN_LIMITS),
    section('Decisions by task', decisionItems(ex.decisions)),
    section('Accepted only by the run', ex.acceptances.map((a) => `- ${a.id} (${a.type}): ${a.title}`)),
    section('Blocked tasks', blockItems),
    section('Left for the next build', leftForNextBuild(lines).map((x) => `- ${x.task} (${x.where}): ${x.finding}`)),
    section('Requirements marked unclear', ex.unclear.map((u) => `- ${u.requirement}: ${u.against} decision${u.against === 1 ? '' : 's'} against it${u.contradicted ? ', contradicted by a decision' : ''}`)),
    section('Briefs whose plan was off', plansOff(lines).map((p) => `- ${p.task} brief ${p.id}: files outside its bounds ${p.strays.join(', ')}`)),
  ].join('\n')
}
// the scorecard as one line for the pipeline efficiency notes
const scorecardLine = (lines, extra, blocks) => {
  const sc = scorecard(lines, extra, blocks)
  return `${PASS.slice(0, 10)} ${I.runID} briefs ${sc.briefs}; first try ${sc.firstTryShare}; rounds ${sc.roundsPerTask.map((t) => `${t.task} ${t.rounds}`).join(', ') || 'none'}; blocked ${sc.blockedByReason.map((b) => `${b.reason} ${b.count}`).join(', ') || 'none'}; decisions ${sc.decisionsRecorded}; unclear ${sc.requirementsUnclear}; turns per brief ${turnsText(sc.turnsPerBrief)}; planner share ${shareText(sc.plannerShare)}`
}
// saveEndOfRun writes the list to the run folder's end-of-run.md, from the whole run log as the file holds it and the blocks found so far, and, when the run finished, adds the scorecard's line to the efficiency notes the run names unless they already hold a line for this run; it returns the text. known: IDs of tasks and contracts the saved state names.
// readUsage reads this pass's turns and tokens from the host's transcripts with run-usage.sh and puts them on each brief and planner line made this pass: a line already saved is logged again with them, and the later line replaces it. It adds one usage line for the pass. Usage that can't be read is not available; the run goes on.
const NA = 'not available'
async function readUsage() {
  if (!LABELS.size) return
  USAGE_READS++
  const marker = `read run usage ${I.runID} ${PASS} ${USAGE_READS}`
  const want = [...new Set([...LABELS.values()].flat())]
  const r = await step(marker, 'Build',
    `${HEAD(I.runFolder)}\n\nRun this command, which only reads, and return its output, one JSON object, parsed, in usage. Change nothing.\n\nsh ${shq(I.pluginRoot + '/skills/build/run-usage.sh')} ${[marker, ...want].map(shq).join(' ')}`,
    obj({ usage: { type: 'object' } }, ['usage']))
  const u = good(r) && r.usage && r.usage.found ? r.usage : null
  if (!u) log('read run usage: the pass\'s transcripts were not found; turns and tokens are not available')
  const byLabel = new Map(((u && u.labels) || []).map((x) => [x.label, x]))
  const sum = (xs, k) => xs.reduce((a, x) => a + ((x.tokens && x.tokens[k]) || 0), 0)
  for (const [line, labels] of LABELS) {
    const found = labels.map((l) => byLabel.get(l)).filter(Boolean)
    const ok = found.length && found.every((x) => x.available)
    const usage = ok ? { turns: found.reduce((a, x) => a + x.turns, 0), tokens: { input: sum(found, 'input'), cacheCreation: sum(found, 'cacheCreation'), cacheRead: sum(found, 'cacheRead'), output: sum(found, 'output') } } : { turns: NA, tokens: NA }
    const i = RUN_LOG.indexOf(line)
    if (i >= LOG_SAVED) Object.assign(line, usage)
    else logLine({ ...line, ...usage })
  }
  LABELS.clear()
  logLine(u ? { kind: 'usage', id: PASS, agents: u.agents, notAvailable: u.notAvailable, tokens: u.total } : { kind: 'usage', id: PASS, agents: NA, notAvailable: NA, tokens: NA })
}
async function saveEndOfRun(blocks, known, finished) {
  await readUsage()
  const lines = await readLog()
  const groups = decisionIdsByTask(lines)
  const contradicted = contradictedIds(lines)
  let decisions = [], reqs = []
  if (groups.length || contradicted.length) {
    const rd = await step('read decisions', 'Build',
      `${HEAD(I.runFolder)}\n\nRun mason show on each decision ID below and on each ID under 'Contradicted'. Change nothing. Return decisions: one for each decision ID, with its task (the task it is grouped under), its title, its status as the first line of mason show gives it, options (the bullets of its Options section, word for word, each holding the option and its cost; empty when it has none) and against (the IDs of the requirements the decision's bears_on links name; a requirement named only in its text or reached by another link does not count). Return requirements: the IDs under 'Contradicted' that are records of type requirement.\n\nDecision IDs by task:\n${groups.map((g) => `${g.task}: ${g.ids.join(' ')}`).join('\n')}\n\nContradicted:\n${contradicted.join(' ') || 'none'}`, S.readDecisions)
    if (good(rd)) { decisions = rd.decisions; reqs = rd.requirements }
    else log('read decisions failed: the list gives no decisions')
  }
  const candidates = acceptanceCandidates(lines, known)
  let acceptances = []
  if (candidates.length) {
    const ra = await step('read acceptances', 'Build',
      `${HEAD(I.runFolder)}\n\nRun mason show on each ID below. Change nothing. Return acceptances: those whose status is accepted and whose 'set by' line ends with ', actor ${ACTOR}' (a status a person set since names someone else, so leave it out), each with its ID, its type and its title.\n\nIDs:\n${candidates.join('\n')}`, S.readAcceptances)
    if (good(ra)) acceptances = ra.acceptances
    else log('read acceptances failed: the list gives no acceptances')
  }
  const text = endOfRunList(lines, blocks, { decisions, acceptances, unclear: unclear(decisions, reqs) })
  await step('save end-of-run list', 'Build',
    `${HEAD(I.runFolder)}\n\n${exactly(`printf '%s' ${shq(text)} > ${shq(I.runFolder + '/end-of-run.md')}`)}`)
  if (I.efficiencyNotes && finished) {
    await step('add scorecard to efficiency notes', 'Build',
      `${HEAD(I.runFolder)}\n\n${exactly(`grep -qF ${shq(' ' + I.runID + ' ')} ${shq(I.efficiencyNotes)} 2>/dev/null || printf '%s\\n' ${shq(scorecardLine(lines, { decisions: decisions.length, unclear: unclear(decisions, reqs).length }, blocks))} >> ${shq(I.efficiencyNotes)}`)}`)
  }
  return text
}

// a block or a refusal: kind is 'blocked' (stops the task until a person deletes its block file) or 'refused' (an unaccepted task, rechecked on every run) or 'dependent' (a dependency is blocked, or stopped or held back in this pass; rechecked on every run); cls is one of BLOCK_CLASSES
const makeBlock = (task, reason, lastVerdict, openFindings, kind, cls) => ({ task, reason, lastVerdict, openFindings, kind, class: BLOCK_CLASSES.includes(cls) ? cls : 'other' })

// the block for a task this pass doesn't build: a dependency is blocked, or else one stopped without a block or is itself held back (held); null when neither. Both kinds are 'dependent', so a re-run checks them again
function holdBack(id, deps, blockedBy, held) {
  const blocked = deps.find((d) => blockedBy[d])
  if (blocked) return makeBlock(id, `${id} depends on blocked task ${blocked}`, '', [], 'dependent', 'depends on blocked task')
  const by = deps.find((d) => held.has(d))
  return by ? makeBlock(id, `${id} is held back by ${by}, which didn't finish in this pass`, '', [], 'dependent', 'held back by a stopped task') : null
}
const recordBlock = (folder, b) => record(folder, { task: b.task }, { ok: true, problem: '', blocked: true, ...b }, 'Build')
// the last 'Verdict:' line of a review report, lowercased; empty when there is none
const verdictLine = (r) => { const m = r.match(/^Verdict:\s*(.+)$/gmi); return m ? m[m.length - 1].replace(/^Verdict:\s*/i, '').trim().toLowerCase() : '' }
// the code review's definition of a low-severity finding, which the task and change contract reviews in a run share word for word
const LOW_SEVERITY = 'a finding that changes no behaviour, test, type or interface (wording, naming, comment style) is low severity'
// a finding as one line: its text, then its paste-in fix or why none can be given
const findingLine = (f) => `${f.text}${f.fix ? ` (fix: ${f.fix})` : f.why ? ` (no fix: ${f.why})` : ''}`
// what a task or change contract review in a run is told about its findings: the code review's low-severity definition and the fields of each finding; round 3 is told it is the last
function findingsAsk(n) {
  return `This is review round ${n} of 3. Use this definition: ${LOW_SEVERITY}. Return every finding in findings, each with text (the finding), low (true when it is low severity by that definition), fix (the exact text to paste in, naming the text it replaces; empty when none can be given), why (why no fix can be given; empty when one is), needsDecision (true when its fix needs a decision only the person can make) and contradicts (the IDs of the accepted decisions or requirements its fix goes against; empty when none).${n === 3 ? ' This is the third and last round: give each finding the exact text to paste in, or say in why why none can be given.' : ''}`
}
// how a task or change contract review round in a run settles. ready: the reviewer says ready, or every finding is low severity; its low findings are left open. next: round 1 or 2, so every fix is applied and the review runs again. In round 3, apply: the paste-in fixes are applied and the record accepted, leaving open the low findings with no fix; or block, with why, when a fix to apply needs a decision or contradicts an accepted record, or a finding above low severity has no fix (a round 3 that isn't ready and gives no findings blocks with no why)
function settle(n, verdict, findings) {
  const above = findings.filter((f) => !f.low)
  if (verdict === 'ready' || (findings.length && !above.length)) return { action: 'ready', why: '', left: findings.filter((f) => f.low) }
  if (n < 3) return { action: 'next', why: '', left: [] }
  const block = (why) => ({ action: 'block', why, left: [] })
  if (!findings.length) return block('')
  const applied = findings.filter((f) => !f.low || f.fix)
  if (applied.some((f) => f.needsDecision)) return block('a fix needs a decision')
  const against = [...new Set(applied.flatMap((f) => f.contradicts || []))]
  if (against.length) return block(`a fix contradicts ${against.join(', ')}`)
  if (above.some((f) => !f.fix)) return block('a finding above low severity has no paste-in fix')
  return { action: 'apply', why: '', left: findings.filter((f) => f.low && !f.fix) }
}
// reviewLine adds a task or change contract review round's run log line, flushed at once: what is 'task review' or 'change contract review'; settled is settle's action
async function reviewLine(task, what, n, verdict, findings, settled) {
  logLine({ kind: 'review-round', task, what: `${what} round ${n}`, verdict, findings: findings.filter((f) => !f.low).map((f) => f.text), deferred: findings.filter((f) => f.low).map((f) => f.text), settled })
  await flushLog()
}
// fixesLine adds the run log line of a review round's fixes: ended is 'applied', 'left' (the drafter left the fixes in left) or 'failed: <problem>'; examplesBuilt, for a change contract's round 3, whether its examples built after the fixes
async function fixesLine(task, what, n, ended, left, examplesBuilt) {
  logLine({ kind: 'review-fixes', task, what: `${what} round ${n}`, ended, left: left || [], ...(examplesBuilt === undefined ? {} : { examplesBuilt }) })
  await flushLog()
}
// settledLine adds the run log line of a review that settled: the low-severity findings it leaves open for the end-of-run list; a later pass's line for the same review replaces it
async function settledLine(task, what, n, left) {
  logLine({ kind: 'review-settled', task, what, n, left: left.map((f) => f.text) })
  await flushLog()
}

// a task's stages run in this order
const STAGES = ['contract', 'measure', 'plan', 'waves', 'rounds']

// a task gets at most this many rounds of slow tests, review and fix briefs
const ROUNDS = 3
const ROUNDS_TEXT = ['no', 'one', 'two', 'three', 'four', 'five'][ROUNDS] || String(ROUNDS)

// the wall-clock limit of the slow measurement and of the slow test step
const SLOW_LIMIT = '60m'

// the gate's steps, any of which can fail a brief; the api step's symbol comparison runs after them and only lists drift
const GATE_STEPS = ['format', 'build', 'check', 'test']

// ---- write-tasks ----
const WT = `${I.runFolder}/write-tasks`
const accepted = []
let symbolsCommand = ''
let writeTasksOK = false
// task ID -> the IDs of the tasks it depends on
let dependsOn = {}
// tasks the write-tasks stage blocked: {task, reason, lastVerdict, openFindings, kind}; a task never drafted is named by its outline's title
let writeBlocked = []

// the agent calls the write-tasks stage made, for its run log line
const WT_CALLS = []
async function wtA(prompt, opts) {
  const r = await A(prompt, opts)
  WT_CALLS.push({ label: opts.label, agentType: opts.agentType || 'run step', model: opts.model || AGENT_MODELS[opts.agentType] || '', ended: good(r) ? 'ok' : (r ? r.problem || 'not ok' : 'no result') })
  return r
}
const wtStep = (label, phase, prompt, schema) => wtA(prompt, { label, phase, schema: schema || S.step, model: 'sonnet', effort: 'low' })
// the decisions the drafters recorded, by task (or outline title when the outline has no task)
const wtDecisions = (stage) => (stage.tasks || []).filter((e) => e.decisions.length).map((e) => ({ task: e.task || e.title, ids: e.decisions }))
// logWriteTasks adds the stage's line to the run log; decisions defaults to the stage's
async function logWriteTasks(stage, calls0, problem, decisions) {
  logLine({ kind: 'write-tasks', agents: WT_CALLS, tasks: accepted.slice(), blocked: stage.blocked || [],
    decisions: decisions || wtDecisions(stage),
    ended: problem || 'ok', cost: { model: 'mixed', agents: AGENT_CALLS - calls0 } })
  await flushLog()
}

async function writeTasks() {
  const calls0 = AGENT_CALLS
  const pre = await wtA(`${HEAD(WT)}\n\nSplit the PRD into task outlines in build order.`,
    { label: 'pre-planner', phase: 'Write tasks', agentType: 'foreman:pre-planner', schema: S.outlines })
  if (!good(pre)) {
    await record(WT, { prd: I.prd }, pre || { ok: false, problem: 'pre-planner failed' }, 'Write tasks')
    log('write-tasks: no outlines' + (pre ? ': ' + pre.problem : ''))
    await logWriteTasks({}, calls0, 'no outlines' + (pre && pre.problem ? ': ' + pre.problem : ''))
    return
  }
  const stage = { outlines: pre.outlines, tasks: [], blocked: [] }
  const blockTask = (task, reason, lastVerdict, openFindings, cls) => {
    stage.blocked.push(makeBlock(task, reason, lastVerdict, openFindings, 'blocked', cls))
    log(`write-tasks: ${task} blocked: ${reason}`)
  }
  for (const o of pre.outlines) {
    const entry = { title: o.title, task: null, reviews: [], decisions: [], accepted: false }
    stage.tasks.push(entry)
    const outline = `Outline:\n- title: ${o.title}\n- delivers: ${o.delivers || ''}\n- requirements to read with mason show: ${(o.requirements || []).join(', ')}\n- depends on: ${(o.dependsOn || []).join(', ') || 'nothing'}`
    const d = await wtA(`${HEAD(WT)}\n\nDraft one task from this outline, written as proposed. This is a run: the outline and the requirements' text below are what was said, so take the task's Intent and Value from them, invent nothing, and link every listed requirement with mason new task --implements <requirement>.\n${outline}\nPRD: ${I.prd}\nInitiative slug: ${pre.initiative}`,
      { label: 'draft ' + o.title, phase: 'Write tasks', agentType: 'foreman:task-drafter', schema: S.draft })
    if (!good(d) || !d.task) { log(`write-tasks: no draft for "${o.title}"`); continue }
    entry.task = d.task
    entry.decisions.push(...(d.decisions || []))
    if ((d.contradicts || []).length) { blockTask(entry.task, `${entry.task}: the run's pick contradicts ${d.contradicts.join(', ')}`, '', [], 'contradicts'); continue }
    let ready = false
    let blockedNow = false
    let findings = []
    let left = []
    const stop = (why, r) => { blockTask(entry.task, why, r.verdict, r.findings.map(findingLine), 'review not settled'); blockedNow = true }
    for (let n = 1; n <= 3; n++) {
      if (n > 1) {
        const f = await wtA(`${HEAD(WT)}\n\nTask ${entry.task} is proposed. Run mode: apply findings to proposed task ${entry.task} in place, changing only what they name; where a finding gives the exact text to paste in, paste it in:\n${findings.map(findingLine).join('\n')}`,
          { label: `revise ${entry.task}`, phase: 'Write tasks', agentType: 'foreman:task-drafter', schema: S.draft })
        if (!good(f)) { log(`write-tasks: ${entry.task} not revised`); break }
        entry.decisions.push(...(f.decisions || []))
        if ((f.contradicts || []).length) { blockTask(entry.task, `${entry.task}: the run's pick contradicts ${f.contradicts.join(', ')}`, '', [], 'contradicts'); blockedNow = true; break }
        await fixesLine(entry.task, 'task review', n - 1, 'applied', f.left)
      }
      const r = await wtA(`${HEAD(WT)}\n\nReview task ${entry.task}. This is a run from PRD ${I.prd}: also do your In a run checks.\n${findingsAsk(n)}`,
        { label: `review ${entry.task} (${n})`, phase: 'Write tasks', agentType: 'foreman:task-reviewer', schema: S.taskReview })
      if (!good(r)) { log(`write-tasks: review of ${entry.task} failed`); break }
      entry.reviews.push({ verdict: r.verdict, findings: r.findings.map(findingLine) })
      if (r.block === 'trace' || r.block === 'scope') {
        const why = r.block === 'trace' ? `${entry.task} doesn't trace to an accepted requirement: ${r.blockDetail}` : `${entry.task} goes past the PRD's scope: ${r.blockDetail}`
        blockTask(entry.task, why, r.verdict, r.findings.map(findingLine), r.block)
        blockedNow = true
        break
      }
      const sr = settle(n, r.verdict, r.findings)
      await reviewLine(entry.task, 'task review', n, r.verdict, r.findings, sr.action)
      if (sr.action === 'ready') { ready = true; left = sr.left; break }
      if (sr.action === 'block') { stop(`${entry.task}: review didn't settle it after the third round${sr.why ? ': ' + sr.why : ''}`, r); break }
      if (sr.action === 'apply') {
        const f = await wtA(`${HEAD(WT)}\n\nTask ${entry.task} is proposed. Run mode: apply the third review round's paste-in fixes to proposed task ${entry.task} in place: for each, replace the text it names with the text it gives, and change nothing else. Return in left each paste-in fix you couldn't apply, with why.\n${r.findings.filter((x) => x.fix).map(findingLine).join('\n')}`,
          { label: `apply fixes ${entry.task}`, phase: 'Write tasks', agentType: 'foreman:task-drafter', schema: S.draft })
        if (!good(f)) { await fixesLine(entry.task, 'task review', 3, `failed: ${f ? f.problem : 'apply fixes step failed'}`, []); stop(`${entry.task}: round 3's paste-in fixes were not applied: the step that applies them failed`, r); break }
        entry.decisions.push(...(f.decisions || []))
        if ((f.contradicts || []).length) { blockTask(entry.task, `${entry.task}: the run's pick contradicts ${f.contradicts.join(', ')}`, '', [], 'contradicts'); blockedNow = true; break }
        if ((f.left || []).length) { await fixesLine(entry.task, 'task review', 3, 'left', f.left); stop(`${entry.task}: round 3's paste-in fixes were not applied: the drafter left ${f.left.join('; ')}`, r); break }
        await fixesLine(entry.task, 'task review', 3, 'applied', [])
        ready = true
        left = sr.left
        break
      }
      findings = r.findings
    }
    if (blockedNow) continue
    if (!ready) { log(`write-tasks: ${entry.task} not ready after review; left unaccepted`); continue }
    const acc = await wtStep('accept ' + entry.task, 'Write tasks',
      `${HEAD(WT)}\n\nRun mason show ${entry.task}. Only if its status is proposed, run mason status accepted --by ${ACTOR} ${entry.task}, then confirm with mason show. Return accepted true when the task is accepted by this run.`, S.accept)
    if (good(acc) && acc.accepted) { entry.accepted = true; accepted.push(entry.task); await settledLine(entry.task, 'task review', entry.reviews.length, left) }
    else log(`write-tasks: ${entry.task} not accepted by the run`)
  }
  // an outline that ends with no accepted task, because a step failed, is a block too, so its dependents are blocked through it
  for (const e of stage.tasks) {
    const name = e.task || e.title
    if (!e.accepted && !stage.blocked.some((b) => b.task === name)) blockTask(name, `${name} was not ${e.task ? 'accepted' : 'drafted'}: a step failed`, '', [], 'other')
  }
  // dependencies are named by task ID, or by outline title when the outline has no task
  const byTitle = {}
  for (const e of stage.tasks) byTitle[e.title] = e.task || e.title
  for (const o of pre.outlines) dependsOn[byTitle[o.title]] = (o.dependsOn || []).map((t) => byTitle[t] || t)
  const st = await wtStep('save tasks', 'Write tasks',
    `${HEAD(WT)}\n\n${exactly(`mkdir -p ${shq(WT)} && printf '%s' ${shq(JSON.stringify({ tasks: accepted, dependsOn, blocked: stage.blocked, decisions: wtDecisions(stage) }))} | jq . > ${shq(WT + '/tasks.json')}`)}`)
  stage.tasksSaved = !!good(st)
  writeBlocked = stage.blocked
  if (!good(st)) {
    stage.ok = false
    stage.problem = st ? st.problem : 'save tasks step failed'
    log('write-tasks: tasks not saved; stopping')
    await record(WT, { prd: I.prd, product: I.product }, stage, 'Write tasks')
    await logWriteTasks(stage, calls0, 'tasks not saved: ' + stage.problem)
    return
  }
  await logWriteTasks(stage, calls0, stage.ok ? '' : stage.problem)
  await saveSymbols(stage)
}

// saveSymbols saves the symbol table and writes write-tasks' output; a run that stops here resumes at this step, since tasks.json is already saved
async function saveSymbols(stage) {
  const fin = await wtStep('save symbols', 'Write tasks',
    `${HEAD(WT)}\n\nDo these in order.
1. Pick one tracked file in ${I.worktree} that a toolset covers (try git ls-files; use the first that works). Run mason toolset ${I.product} <that file> and take the command of the tool in its tools list named symbols.
2. Run that command once with sh -c in ${I.worktree}, saving its stdout to ${WT}/symbols.json.
If the toolset has no symbols tool, say so in problem and return an empty symbolsCommand with ok true.
Return tasks (the task IDs: ${JSON.stringify(accepted)}) and symbolsCommand (the command, with ./... as it was run).`, S.finish)
  if (good(fin)) symbolsCommand = fin.symbolsCommand || ''
  if (!symbolsCommand) log('write-tasks: no symbols tool; no fresh tables')
  stage.symbolsCommand = symbolsCommand
  stage.ok = !!good(fin)
  stage.problem = good(fin) ? (fin.problem || '') : (fin ? fin.problem : 'save step failed')
  writeTasksOK = stage.ok
  await record(WT, { prd: I.prd, product: I.product }, stage, 'Write tasks')
}

// ---- resume: what the run folder already holds ----
function resumeState() {
  return step('resume state', 'Write tasks',
    `${HEAD(I.runFolder)}\n\nRead what the run folder holds, using jq, and change nothing.
- head is what git rev-parse HEAD prints in ${I.worktree}.
- writeTasks.dependsOn is tasks.json's .dependsOn, or {} when absent; writeTasks.blocked is its .blocked, or [] when absent; writeTasks.decisions is its .decisions, or [] when absent. writeTasks.logged is true when ${I.runFolder}/run-log.jsonl exists and has a line whose .kind is write-tasks, else false.
- writeTasks.tasksSaved is true when ${WT}/tasks.json exists, and tasks is then its .tasks (else []). writeTasks.saved is true only when tasksSaved and ${WT}/output.json exists with .ok true; symbolsCommand is then output.json's .symbolsCommand (empty when absent), else ''.
- For each task ID at 1-based position p in those tasks, its folder is ${I.runFolder}/tasks/<p as two digits>-<ID>. Return one entry per task:
  - block: when block/output.json exists with .blocked true and .kind 'blocked', the object {reason, lastVerdict, openFindings, class} from it (class 'other' when absent), else omit it;
  - saved: the names, in the order ${STAGES.join(', ')}, of the stages whose <stage>/output.json exists with .ok true, except that plan counts only when plan/input.json also has a non-empty .setup.taskStart;
  - taskStart: plan/input.json .setup.taskStart, trailer: plan/input.json .trailer, and contract: plan/input.json .setup.contract (empty when absent), when plan counts, else '';
  - measure: measure/output.json when measure counts, else null;
  - spans: spans/output.json .spans, [] when that file is absent;
  - briefs: plan/output.json .briefs mapped to {id, wave, title, model, test, bounds, derived}, when plan counts, else [];
  - passed: the IDs of the direct subfolders of waves/briefs/ (not folders deeper down) whose output.json has .gatePassed true;
  - implemented: one {id, waveStart, result} for each direct subfolder of waves/briefs/ whose output.json has .implemented true and .gatePassed false: its ID, its .waveStart and its .result;
  - failed: one {id, waveStart, restarts, recuts, problem, gate, commits, result} for each direct subfolder of waves/briefs/ whose output.json has .gatePassed false and .implemented not true: its ID, its .waveStart (empty when absent), its .restarts (0 when absent), its .recuts (0 when absent), its .problem, its .gate (a list, [] when absent), its .commits (a list, [] when absent) and its .result (null when absent);
  - contractWrong: contract-wrong/output.json .count (0 when absent), and contractActions: its .actions (a list, [] when absent);
  - revision: contract-wrong/output.json .revision when present, else null; when present, add to it briefs: revision/plan/output.json .briefs, whole, when that file exists with .ok true, else [], and passed, implemented and failed, read from the direct subfolders of revision/waves/briefs/ exactly as passed, implemented and failed are read from waves/briefs/ above;
  - rounds: one entry per folder round-<n> in the task's folder, in order of n, each {n, saved, slow, review, fixPlan, fixWaves}: saved is the names, in the order slow-tests, review, fix-plan, fix-waves, of the round's stages whose round-<n>/<stage>/output.json exists with .ok true; slow and review are the output.json of round-<n>/slow-tests and round-<n>/review when saved, else null; fixPlan is round-<n>/fix-plan/output.json .briefs when fix-plan is saved, else []; fixWaves is {passed, implemented, failed} read from the direct subfolders of round-<n>/fix-waves/briefs/ exactly as passed, implemented and failed are read from waves/briefs/ above. A task with no round folder has rounds [].
  - The stage 'rounds' counts as saved only when rounds/output.json (in the task's folder) exists with .ok true.
A run folder with nothing saved gives writeTasks.saved and tasksSaved false and tasks [].`, S.resume)
}

// whether the planner's answer to a task's first 'contract wrong' report sends the change contract back to its drafter: the planner finds no re-cut brief can fit, the task has a change contract, and it was never sent back before
function sendsBack(rc, contract, actions) {
  return !!(rc && rc.ok && rc.action === 'revise' && contract && !(actions || []).includes('revise'))
}

// the lines that follow the drafter's revise-mode brief when a brief's 'contract wrong' report sends the change contract back
function sentBackText(plan, briefID, report, why) {
  return `\nThe change contract ${plan} was accepted, and a brief built from it reported that it doesn't fit the code; the build set it back to proposed. Revise it so a brief can fit it, changing only what the report needs.\n- the brief: ${briefID}\n- its 'contract wrong' report: ${report}\n- the planner's finding that no re-cut brief can fit: ${why}`
}

// the planner's prompt to re-plan a task's briefs against its revised change contract: each brief not yet built, re-cut to the revision, and a brief for code already built that the revision changes
function replanPrompt(head, id, plan, briefs, passed, report, rules) {
  const list = briefs.map((b) => `- ${b.id} (wave ${b.wave}${passed.includes(b.id) ? ', built' : ''}): ${b.title}`).join('\n')
  return `${head}\n\nRe-plan task ${id} against its revised change contract ${plan}, accepted by the run after a brief reported 'contract wrong'.\nThe report: ${report}\nThe briefs planned before the revision:\n${list}\n\nReturn the briefs the revision affects: each brief not yet built, re-cut to fit the revision (keep its id), and a brief with a new id for code already built that the revision changes. Leave out a built brief the revision doesn't change. At most one brief is wave 0, for tests the revision adds or changes. ${rules}`
}

// a task's spans when it is taken up again at head: the spans saved for it (when none are, or they start elsewhere because its plan was made again, one from its task start), any left open by a pass the host stopped closed at the head the pass started from, then a new open span from head
function takenUp(taskStart, spans, passHead, head) {
  const saved = spans.length && spans[0].from === taskStart ? spans : [{ from: taskStart, to: '' }]
  const before = saved.map((x) => (x.to ? x : { from: x.from, to: passHead }))
  return [...before, { from: head, to: '' }]
}

// the git ranges holding a task's own commits, in order: one per span, an open span running to HEAD, an empty closed span left out
function ownRanges(spans) {
  return spans.filter((x) => !(x.to && x.to === x.from)).map((x) => `${x.from}..${x.to || 'HEAD'}`)
}

// throws away the run worktree's uncommitted changes (an unfinished cherry-pick, revert or merge, and untracked files, but not ignored ones) and gives its head
function cleanWorktree(label, folder) {
  const g = `git -C ${shq(I.worktree)}`
  return step(label, 'Build',
    `${HEAD(folder)}\n\nRun this one command with Bash, exactly as written, changing nothing in it, and run no other command. Return ok true and head, the last line of its output, when it exits 0; otherwise return ok false with its output in problem.\n\n${g} cherry-pick --abort 2>/dev/null; ${g} revert --abort 2>/dev/null; ${g} merge --abort 2>/dev/null; ${g} reset -q --hard HEAD && ${g} clean -fdq && ${g} rev-parse HEAD`,
    obj({ head: STR }, ['head']))
}

// after a task stops without a block: its uncommitted changes are thrown away, so no later task commits them, and its spans are saved closed at the head it stopped at; false when the worktree couldn't be cleaned, which ends the pass
async function afterStop(id, pos, spans) {
  const TF = `${I.runFolder}/tasks/${String(pos).padStart(2, '0')}-${id}`
  const c = await cleanWorktree(`${id} stop clean`, TF)
  if (!good(c)) { log(`${id}: stopped, and its uncommitted changes could not be thrown away, so the pass ends: ${(c && c.problem) || 'clean step failed'}`); return false }
  if (spans.length) await record(`${TF}/spans`, { task: id }, { ok: true, problem: '', spans: spans.map((x) => (x.to ? x : { from: x.from, to: c.head })) }, 'Build')
  return true
}

// saves, closed at head, the spans a pass the host stopped left open, so a later pass never closes them at its own head; false when one couldn't be saved. The spans read into tasks stay open: takenUp closes them at the same head
async function closeOpenSpans(tasks, order, head) {
  for (const t of tasks) {
    const pos = order.indexOf(t.id)
    if (!head || pos < 0 || (t.saved || []).includes('rounds') || !(t.spans || []).some((x) => !x.to)) continue
    const st = await record(`${I.runFolder}/tasks/${String(pos + 1).padStart(2, '0')}-${t.id}/spans`, { task: t.id }, { ok: true, problem: '', spans: t.spans.map((x) => (x.to ? x : { from: x.from, to: head })) }, 'Build')
    if (!good(st)) return false
  }
  return true
}

// ---- per task ----
// the task's part of the run log: its review rounds, the decisions and contradictions its agents reported, and its change contract
const newTaskLog = () => ({ rounds: [], decisions: [], contradicts: [], contract: '', spans: [] })
async function buildTask(id, pos, s) {
  const T = newTaskLog()
  const r = await buildTaskIn(id, pos, s, T)
  return { ...r, log: T }
}
async function buildTaskIn(id, pos, s, T) {
  // a planning agent's run log line, with the planner's notes; coverage, when given, is {uncovered, unknown, notFound}
  const planLine = (round, what, p, agentLabel, coverage) => {
    T.decisions.push(...((p && p.decisions) || []))
    T.contradicts.push(...((p && p.contradicts) || []))
    logLine({ kind: 'planner', task: id, round, what, model: AGENT_MODELS['foreman:planner'], briefs: good(p) && p.briefs ? p.briefs.map((b) => b.id) : [], ...(coverage ? { coverage } : {}), notes: (p && p.notes) || [], decisions: (p && p.decisions) || [], contradicts: (p && p.contradicts) || [], hitCap: hitCap(p), ended: good(p) ? 'ok' : (p && p.problem) || 'planner failed', cost: { model: AGENT_MODELS['foreman:planner'], agents: 1 } }, [agentLabel])
  }
  if (s.saved.includes('rounds') && s.saved.length === STAGES.length) {
    log(`${id}: finished; not built again`)
    return { id, stages: { rounds: true }, skipped: 'finished' }
  }
  // the task check: before any stage, refuse a task that isn't accepted and block one that names no product
  {
    const tc = await step(`${id} task check`, 'Build',
      `${HEAD(`${I.runFolder}/tasks/${String(pos).padStart(2, '0')}-${id}/check`)}\n\nRun mason show ${id} and return status as its first line gives it. Return namesProduct true when the task's content names a product, as the 'Find the product repo' section of ${SKILL('draft-change-contract')} defines a reference to one, else false. Change nothing.`, S.taskCheck)
    const CK = `${I.runFolder}/tasks/${String(pos).padStart(2, '0')}-${id}`
    if (!good(tc)) {
      await record(`${CK}/check`, { task: id }, tc || { ok: false, problem: 'task check step failed' }, 'Build')
      log(`${id}: task check failed`)
      return { id, stages: {} }
    }
    // every task in `accepted` was written by this run for the run's product, so only a task from elsewhere is judged by its content
    const names = accepted.includes(id) || tc.namesProduct
    const reason = tc.status !== 'accepted'
      ? `${id} is ${tc.status}, not accepted: the build refuses a task accepted neither by the person nor by the run`
      : !names ? `${id} names no product` : ''
    if (reason) {
      const blocked = makeBlock(id, reason, '', [], tc.status !== 'accepted' ? 'refused' : 'blocked', tc.status !== 'accepted' ? 'not accepted' : 'names no product')
      await recordBlock(`${CK}/block`, blocked)
      log(`${id}: blocked: ${reason}`)
      return { id, stages: {}, blocked }
    }
  }
  // the task starts at its first stage whose output isn't saved; later stages' saved output is ignored, so a stage is redone by deleting its output
  let start = 0
  while (start < STAGES.length && s.saved.includes(STAGES[start])) start++
  const skip = (name) => start > STAGES.indexOf(name)
  const nn = String(pos).padStart(2, '0')
  const TF = `${I.runFolder}/tasks/${nn}-${id}`
  const stages = {}
  const done = async (name, input, out) => {
    stages[name] = !!good(out)
    await record(`${TF}/${name}`, input, out || { ok: false, problem: `${name} agent failed` }, 'Build')
    if (!good(out)) log(`${id}: ${name} failed${out ? ': ' + out.problem : ''}`)
    return good(out)
  }
  const H = (name) => HEAD(`${TF}/${name}`)
  // the run's pick for a choice above the bar contradicts an accepted record: the task stops here
  const blockOnPick = async (contradicts) => {
    const blocked = makeBlock(id, `${id}: the run's pick contradicts ${contradicts.join(', ')}`, '', [], 'blocked', 'contradicts')
    await recordBlock(`${TF}/block`, blocked)
    log(`${id}: blocked: ${blocked.reason}`)
    return { id, stages, blocked }
  }

  // contract: draft, review and accept (or re-check) the task's change contract; rev, the change contract's revision after a 'contract wrong' report, is reviewed and settles the same way
  async function contract(rev) {
    const CF = rev ? `${TF}/revision/contract` : `${TF}/contract`
    const CH = HEAD(CF)
    const LP = rev ? `${id} revision` : id
    const st = await step(`${LP} contract state`, 'Build',
      `${CH}\n\nRead mason show ${id} (the plans in by derived_from, each with its status) and run mason gate ${id}. Return state:
- none: no plan derived from the task is in force (there is none, or all are dropped);
- proposed: a plan derived from the task is proposed;
- recheck: gate exits 1 saying the accepted change contract's link needs a re-check because the task was revised;
- ready: gate exits 0 and the task has an accepted change contract.
Return plan (the plan's ID, or empty for none) and priorRounds: for proposed, the number of this draft's review rounds already recorded, counted as the 'Count the rounds' section of ${SKILL('review-change-contract')} counts them (round records on the plan's current revision, observed after its latest re-draft record), else 0. Return lastReport: for proposed with priorRounds above 0, the body of the latest of those round records, word for word, else empty. Return lastRound: for proposed with priorRounds above 0, the JSON in ${CF}/round-<priorRounds>/output.json, parsed, when that file exists, else null.`, S.contractState)
    if (!good(st)) { await record(CF, { task: id }, st || { ok: false, problem: 'state step failed' }, 'Build'); log(`${id}: contract state failed`); return false }
    if (st.state === 'ready' && (!rev || rev.state !== REVISION_STATE.sent)) return true
    const info = { task: id, state: st.state, plan: st.plan, rounds: 0, verdicts: [], decisions: [] }
    const finish = async (ok, extra) => {
      const out = { ok, problem: ok ? '' : (extra || 'contract not accepted'), ...info }
      await record(CF, { task: id, state: st.state }, out, 'Build')
      if (!ok) log(`${id}: contract: ${out.problem}`)
      return ok
    }
    // a block: the contract and its task stop here; recorded in the contract stage's output and ${TF}/block
    const blockWith = async (reason, lastVerdict, openFindings, cls) => {
      const blocked = makeBlock(id, reason, lastVerdict, openFindings, 'blocked', cls)
      await record(CF, { task: id, state: st.state }, { ok: false, problem: reason, ...info, blocked: true, reason, lastVerdict, openFindings }, 'Build')
      await recordBlock(`${TF}/block`, blocked)
      log(`${id}: blocked: ${reason}`)
      return { blocked }
    }
    // contraction takes in a drafter's result: its decisions and contradictions go on a contract-drafter run log line, flushed at once; a contradiction blocks
    let drafterN = 0
    const contradiction = async (d, agentLabel) => {
      info.decisions.push(...(d.decisions || [])); T.decisions.push(...(d.decisions || [])); T.contradicts.push(...(d.contradicts || []))
      logLine({ kind: 'contract-drafter', task: id, what: `${rev ? 'revision ' : ''}drafter ${++drafterN}`, decisions: d.decisions || [], contradicts: d.contradicts || [], ended: 'ok', cost: { model: 'opus', agents: 1 } }, [agentLabel])
      await flushLog()
      return (d.contradicts || []).length ? blockWith(`${id}: the change contract's pick contradicts ${d.contradicts.join(', ')}`, '', [], 'contradicts') : null
    }
    const verdictOf = (r) => verdictLine(r) || 'needs changes'
    const acceptPlan = async () => {
      const acc = await step(`${LP} accept contract`, 'Build',
        `${CH}\n\nRun mason show ${plan}. Only if its status is proposed, run mason status accepted --by ${ACTOR} ${plan}, then confirm with mason show and mason gate ${id}. Return ok false if the plan isn't accepted.`)
      return finish(!!good(acc), good(acc) ? '' : 'accept failed')
    }
    const unsettled = (verdict, rep, why) => blockWith(`${plan} and ${id}: review didn't settle the change contract after the third round${why ? ': ' + why : ''}`, verdict, [rep], 'review not settled')
    const brief = (mode) => `${CH}\n\nDraft a change contract in mode ${mode}.\n- task: ${id}\n- workspace: ${I.workspace}\n- product: ${I.product}, its run worktree ${I.worktree}\n- initiative slug: the initiative the task is part_of (read it with mason show ${id})\nThis is a run from PRD ${I.prd}: do your In a run steps.\nReturn noSymbols true when your report is the ### No symbols one; plan is the plan's ID; decisions are the IDs of the decisions you recorded and contradicts the IDs your pick contradicts (empty when none).`
    let plan = st.plan
    let prior = 0
    // the prompt that records a re-draft of the plan
    const redraft = () => `${CH}\n\nThe plan ${plan} was re-drafted. Write the re-draft evidence record exactly as the 'After the drafter' section of ${SKILL('draft-change-contract')} says for a re-draft (its title form, count and body). Then run mason sync and mason validate and fix what they report about the evidence record.`
    if (rev && rev.state === REVISION_STATE.sent) {
      const fail = (why) => blockWith(`${id}: the change contract's revision failed: ${why}`, '', [], 'other')
      if (st.state !== 'ready' && st.state !== 'proposed') return fail(`its state is ${st.state}`)
      if (st.state === 'ready') {
        const ro = await step(`${id} reopen contract after report`, 'Build', `${CH}\n\nRun mason status proposed --by ${ACTOR} ${st.plan} (a plan's status doesn't seal it, so mason revise isn't needed), then confirm with mason show ${st.plan}.`)
        if (!good(ro)) return fail('could not reopen the contract')
      }
      const d = await A(brief(`revise ${st.plan}`) + sentBackText(st.plan, rev.id, rev.report, rev.why), { label: `${id} revise contract after report`, phase: 'Build', model: 'opus', agentType: 'foreman:change-contract-drafter', schema: S.contractDraft })
      if (!good(d)) return fail(`the drafter failed${d ? ': ' + d.problem : ''}`)
      { const b = await contradiction(d, `${id} revise contract after report`); if (b) return b }
      if (!d.plan || d.noSymbols) return fail('the drafter returned no revision')
      if (d.plan !== st.plan) return fail(`the drafter returned ${d.plan}, not ${st.plan}`)
      plan = d.plan
      rev.state = REVISION_STATE.drafted
      await saveCw()
      const rd = await step(`${LP} record re-draft`, 'Build', redraft())
      if (!good(rd)) return finish(false, 're-draft not recorded')
      rev.redrafted = true
      await saveCw()
    } else if (rev) {
      // a revision saved as drafted already has its drafter's result, so a resumed run writes only a missing re-draft record
      if (!rev.redrafted) {
        const rd = await step(`${LP} record re-draft`, 'Build', redraft())
        if (!good(rd)) return finish(false, 're-draft not recorded')
        rev.redrafted = true
        await saveCw()
      }
      prior = st.priorRounds || 0
    } else if (st.state === 'none') {
      const d = await A(brief('new'), { label: `${id} draft contract`, phase: 'Build', model: 'opus', agentType: 'foreman:change-contract-drafter', schema: S.contractDraft })
      if (!good(d)) return finish(false, 'drafter failed' + (d ? ': ' + d.problem : ''))
      { const b = await contradiction(d, `${id} draft contract`); if (b) return b }
      if (d.noSymbols) { info.noSymbols = true; return finish(true) }
      plan = d.plan
    } else if (st.state === 'recheck') {
      const j = await A(`${CH}\n\nTask ${id} was revised since its accepted change contract ${st.plan} was linked. Read mason recheck ${st.plan} ${id}, the plan and the task, and judge whether the contract still holds for the revised task: its change table, examples and tests still cover every scenario and match the task's intent. Return holds and why (a sentence for the record).`,
        { label: `${id} recheck judge`, phase: 'Build', model: 'opus', schema: S.recheck })
      if (!good(j)) return finish(false, 'recheck judgement failed')
      if (j.holds) {
        const r = await step(`${id} recheck`, 'Build', `${CH}\n\nRun mason recheck ${st.plan} ${id} -m ${JSON.stringify(j.why)} and confirm mason gate ${id} now exits 0.`)
        info.rechecked = true
        return finish(!!good(r), good(r) ? '' : 'recheck not recorded')
      }
      const rv = await step(`${id} reopen contract`, 'Build', `${CH}\n\nRun mason status proposed --by ${ACTOR} ${st.plan} (a plan's status doesn't seal it, so mason revise isn't needed), then confirm with mason show ${st.plan}.`)
      if (!good(rv)) return finish(false, 'could not reopen the contract')
      const d = await A(brief(`revise ${st.plan}`), { label: `${id} revise contract`, phase: 'Build', model: 'opus', agentType: 'foreman:change-contract-drafter', schema: S.contractDraft })
      if (!good(d)) return finish(false, 'drafter failed' + (d ? ': ' + d.problem : ''))
      { const b = await contradiction(d, `${id} revise contract`); if (b) return b }
      plan = d.plan || st.plan
      const rd = await step(`${LP} record re-draft`, 'Build', redraft())
      if (!good(rd)) return finish(false, 're-draft not recorded')
    } else {
      prior = st.priorRounds || 0
    }
    info.plan = plan
    T.contract = plan
    let report = st.state === 'proposed' ? (st.lastReport || '') : ''
    const lastVerdict = verdictOf(report)
    // a revision's review has its own name, so its settled line doesn't replace the first draft's
    const WHAT = rev ? 'change contract revision review' : 'change contract review'
    const checkPrompt = `${CH}\n\nDo the pre-round check, the 'Check the contract before the round' section of ${SKILL('review-change-contract')}, for plan ${plan}. Use a scratch clone of ${I.worktree}; change nothing in the worktree. Return passed true when both checks pass (or when the check can't run and that section says to go on to the round). When it fails, passed is false and report is that section's failure report, word for word. The report is empty when passed.`
    const fixPrompt = (resuming) => `${CH}\n\nApply ${resuming ? "the last review round's fixes, resuming a run" : "this review round's fixes"}. This is a run from PRD ${I.prd}: do your In a run steps.\n- task: ${id}\n- workspace: ${I.workspace}\n- mode: fix ${plan}\n- report, word for word:\n${report}\nA fix whose text to paste in already stands in the plan in place of the text it replaces is applied (a pass the host stopped may have applied it): don't paste it again, and don't list it in left.\nReturn plan (its ID), noSymbols false, decisions, contradicts, and left: each paste-in fix you couldn't apply because the text it replaces isn't in the plan, with why (not a finding with no fix, nor one marked Contradicts).`
    // round 3's paste-in fixes as the drafter applies them: the structured findings' fixes settle() screened, given as the report's Fixes section, so the reviewer's prose is not a second source
    const pasteInPrompt = (findings) => `${CH}\n\nApply the third review round's paste-in fixes. This is a run from PRD ${I.prd}: do your In a run steps.\n- task: ${id}\n- workspace: ${I.workspace}\n- mode: fix ${plan}\n- report, word for word:\n## Fixes\n\n${findings.filter((f) => f.fix).map((f, i) => `${i + 1}. ${findingLine(f)}`).join('\n')}\nThe run has screened each fix above: apply each, replacing the text it names with the text it gives, and change nothing else. A fix whose text to paste in already stands in the plan in place of the text it replaces is applied (a pass the host stopped may have applied it): don't paste it again, and don't list it in left.\nReturn plan (its ID), noSymbols false, decisions, contradicts, and left: each paste-in fix you couldn't apply because the text it replaces isn't in the plan, with why.`
    // a round's result, saved beside its evidence record so a re-run settles it as this pass would; fixed is true once round 3's fixes are applied
    const saveRound = (n, verdict, findings, fixed) => record(`${CF}/round-${n}`, { task: id, plan }, { ok: true, problem: '', verdict, findings, report, fixed }, 'Build')
    // the settled line is logged before the accept, so a run stopped after the accept, which finds the contract ready, still lists its low findings
    const settleAccept = async (n, left) => {
      await settledLine(id, WHAT, n, left)
      return acceptPlan()
    }
    // round 3's paste-in fixes: the drafter applies them unless the saved round says it has, the examples build once more, then the run accepts the plan
    const applyAndAccept = async (verdict, findings, left, fixed) => {
      const notApplied = async (ended, leftFixes, why) => {
        await fixesLine(id, WHAT, 3, ended, leftFixes)
        return blockWith(`${plan} and ${id}: round 3's paste-in fixes were not applied: ${why}`, verdict, [report], 'review not settled')
      }
      if (!fixed) {
        const f = await A(pasteInPrompt(findings), { label: `${LP} fix contract 3`, phase: 'Build', model: 'opus', agentType: 'foreman:change-contract-drafter', schema: S.contractDraft })
        if (!good(f)) return notApplied(`failed: ${f ? f.problem : 'fix step failed'}`, [], 'the step that applies them failed')
        { const b = await contradiction(f, `${LP} fix contract 3`); if (b) return b }
        if ((f.left || []).length) return notApplied('left', f.left, `the drafter left ${f.left.join('; ')}`)
        const sr = await saveRound(3, verdict, findings, true)
        if (!good(sr)) return finish(false, 'round 3 fixes not saved')
      }
      const pc = await step(`${LP} post-fix check`, 'Build', checkPrompt, S.precheck)
      if (!good(pc)) return finish(false, 'post-fix check step failed')
      await fixesLine(id, WHAT, 3, 'applied', [], !!pc.passed)
      if (!pc.passed) return blockWith(`${plan} and ${id}: the change contract's examples don't build`, verdict, [pc.report], 'examples do not build')
      return settleAccept(3, left)
    }
    // a round this run saved for the report the state step read settles first, as it would have at the round's end; only a round with no saved result, one saved by hand, settles by its report's verdict alone
    const sameText = (a, b) => String(a || '').replace(/\s+/g, ' ').trim() === String(b || '').replace(/\s+/g, ' ').trim()
    const saved = prior > 0 && st.lastRound && sameText(st.lastRound.report, report) ? st.lastRound : null
    if (saved) {
      const sr = settle(prior, saved.verdict, saved.findings || [])
      if (sr.action === 'ready') return settleAccept(prior, sr.left)
      if (sr.action === 'apply') return applyAndAccept(saved.verdict, saved.findings, sr.left, !!saved.fixed)
      if (sr.action === 'block') return unsettled(saved.verdict, report, sr.why)
    } else if (prior > 0 && (lastVerdict === 'ready' || lastVerdict === 'not reproduced')) return settleAccept(prior, [])
    else if (prior >= 3) return unsettled(lastVerdict, report, '')
    if (prior > 0) {
      const f = await A(fixPrompt(true), { label: `${LP} resume fix contract`, phase: 'Build', model: 'opus', agentType: 'foreman:change-contract-drafter', schema: S.contractDraft })
      if (!good(f)) return finish(false, 'resume fix step failed')
      { const b = await contradiction(f, `${LP} resume fix contract`); if (b) return b }
      await fixesLine(id, WHAT, prior, 'applied', f.left)
    }
    for (let n = prior + 1; n <= 3; n++) {
      info.rounds = n
      const pc = await step(`${LP} pre-round check ${n}`, 'Build', checkPrompt, S.precheck)
      if (!good(pc)) return finish(false, 'pre-round check step failed')
      let verdict
      let findings = []
      if (!pc.passed && n === 3) return blockWith(`${plan} and ${id}: the change contract's examples don't build`, 'needs changes', [pc.report], 'examples do not build')
      if (!pc.passed) { report = pc.report; verdict = 'needs changes' }
      else {
        const rb = await step(`${LP} contract review brief ${n}`, 'Build',
          `${CH}\n\nBuild the reviewer's brief for round ${n} of plan ${plan}, word for word as the 'Run a round' section of ${SKILL('review-change-contract')} gives it, including its 'In a run' bullet (this is a run from PRD ${I.prd}), filled in: the plan ${plan}, task ${id}, the task's accepted decisions (its 'Gather the decisions' section), product ${I.product} at ${I.worktree}, the round number${n > 1 ? ', and the previous round\'s report word for word with which of its fixes the drafter applied (previous report:\n' + report + ')' : ''}. Paste in the text of ${SKILL('testing-method')}, word for word. Add this to the brief, word for word: ${findingsAsk(n)} Return the whole brief in brief.`, S.contractBrief)
        if (!good(rb)) return finish(false, 'review brief step failed')
        const rv = await A(rb.brief, { label: `${LP} contract review ${n}`, phase: 'Build', model: 'opus', agentType: 'loremason:reviewer', schema: S.contractReview })
        if (!good(rv)) return finish(false, 'reviewer failed')
        report = rv.report
        // the report's 'Block:' line decides; the structured field counts only when the report has none
        const bl = rv.report.match(/^Block:\s*(\S+)/gmi)
        const named = (bl ? bl[bl.length - 1].replace(/^Block:\s*/i, '') : (rv.block || '')).trim().toLowerCase()
        const blk = /^(none|n\/a|no|-)[.,;:]?$/.test(named) ? '' : named
        if (blk === 'trace') return blockWith(`${plan} and ${id} don't trace to an accepted requirement: ${rv.blockDetail}`, rv.verdict, [rv.report], 'trace')
        if (blk === 'scope') return blockWith(`${plan} and ${id} go past the PRD's scope: ${rv.blockDetail}`, rv.verdict, [rv.report], 'scope')
        if (blk === 'interface') return blockWith(`${plan} changes a public interface the PRD doesn't call for: ${rv.blockDetail}`, rv.verdict, [rv.report], 'public interface')
        if (blk) return blockWith(`${plan} and ${id}: the review's block "${blk}" is not one of trace, scope or interface`, rv.verdict, [rv.report], 'other')
        const last = verdictLine(rv.report)
        verdict = last === 'ready' && rv.verdict === 'ready' ? 'ready' : (last === rv.verdict ? rv.verdict : 'needs changes')
        findings = rv.findings || []
      }
      info.verdicts.push(verdict)
      if (rev) { logLine({ kind: 'contract-round', task: id, what: `revision round ${n}`, examplesBuilt: !!pc.passed, verdict }); await flushLog() }
      // the round's result is saved before its evidence record, so a run stopped after the record finds it
      const rs = await saveRound(n, verdict, findings, false)
      if (!good(rs)) return finish(false, 'round not saved')
      const sv = await step(`${LP} save contract round ${n}`, 'Build',
        `${CH}\n\nRun mason show ${plan} and take its current (last) revision <rev>. Write this round's evidence record as the 'After each round' section of ${SKILL('review-change-contract')} says (its title form and count), about ${plan}, with this report in its body word for word, once. Then run mason sync and mason validate and fix what they report about the evidence record.\n\nReport:\n${report}`)
      if (!good(sv)) return finish(false, 'round not saved')
      // a failed pre-round check gives no findings: it goes to the drafter like any round 1 or 2 not ready
      const sr = pc.passed ? settle(n, verdict, findings) : { action: 'next', why: '', left: [] }
      await reviewLine(id, WHAT, n, verdict, findings, sr.action)
      if (sr.action === 'ready') return settleAccept(n, sr.left)
      if (sr.action === 'apply') return applyAndAccept(verdict, findings, sr.left, false)
      if (sr.action === 'block') return unsettled(verdict, report, sr.why)
      const f = await A(fixPrompt(false), { label: `${LP} fix contract ${n}`, phase: 'Build', model: 'opus', agentType: 'foreman:change-contract-drafter', schema: S.contractDraft })
      if (!good(f)) return finish(false, 'fix step failed')
      { const b = await contradiction(f, `${LP} fix contract ${n}`); if (b) return b }
      await fixesLine(id, WHAT, n, 'applied', f.left)
    }
    return unsettled(info.verdicts[info.verdicts.length - 1] || 'needs changes', report, '')
  }

const EMPTY_BOUNDS = { symbols: [], helperFiles: [], packages: [], files: [] }
  // a test command that runs the slow tests (a -tags or TAGS value naming it, alone or among several, quoted or not, or a test-slow target; a vet command only compiles them, so its tags don't count), as the message that says so; empty otherwise
  const slowTag = (cmd) => {
    const c = cmd || ''
    const re = /(?:-{1,2}tags|\bTAGS)[=\s]+(?:"([^"]*)"|'([^']*)'|(\S+))/gi
    const runs = c.replace(/\bvet\b[^&|;\n]*/g, '')
    let hit = /\btest-slow\b/.test(runs)
    for (let m = re.exec(runs); m; m = re.exec(runs)) if ((m[1] || m[2] || m[3] || '').split(/[\s,"']+/).includes('slow')) hit = true
    return hit ? `the test command selects the slow tag: ${c}` : ''
  }
  // a brief is bounded by files alone when the task has no change contract; with one, it keeps the symbols, helper files and packages the planner gave, whether or not a toolset covers its files. A plan with a brief that has no test or whose test command selects the slow tag, or a symbol whose operation isn't one of four, isn't ok
  const normalise = (p, contract) => {
    const briefs = p.briefs.map((b) => {
      const bounds = { ...EMPTY_BOUNDS, ...(b.bounds || {}) }
      if (!contract) { bounds.symbols = []; bounds.helperFiles = []; bounds.packages = [] }
      return { ...b, bounds }
    })
    let problem = ''
    for (const b of briefs) {
      if (!problem && !(b.test || '').trim()) problem = `brief ${b.id}: no test command`
      if (!problem && slowTag(b.test)) problem = `brief ${b.id}: ${slowTag(b.test)}`
      for (const y of b.bounds.symbols) {
        if (!problem && !OPS.includes(y.op)) problem = `brief ${b.id}: symbol ${y.name} has operation '${y.op}', not one of add, change body, change signature or remove`
      }
    }
    return problem ? { ...p, briefs, ok: false, problem } : { ...p, briefs }
  }
  // the call sites and golden files a brief's removed or signature-changed symbols reach; the bounds stay as planned. coverage is {uncovered, unknown, notFound}: a symbol's callers come from a symbol table when one holds it, and are worked out from the code itself when none does (a brief coverage found uncovered, a symbol of a covered brief in a file no toolset covers, a brief whose coverage command failed, or every brief when the coverage step failed)
  const derive = async (p, freshPath, coverage) => {
    const briefs = []
    for (const b of p.briefs) {
      const ys = b.bounds.symbols.filter((y) => y.op === 'remove' || y.op === 'change signature')
      if (!ys.length) { briefs.push({ ...b, derived: { callSites: [], goldenFiles: [] } }); continue }
      const unknown = coverage.unknown.find((u) => u.id === b.id)
      const from = coverage.notFound || unknown
        ? `Its coverage could not be found (${coverage.notFound || unknown.why}): work out each symbol's callers from the code itself.`
        : coverage.uncovered.includes(b.id)
          ? 'No listed toolset covers its files, so no symbol table holds its symbols: work out each symbol\'s callers from the code itself.'
          : `Take each symbol's callers (the table's callers list) from the fresh symbol table ${freshPath} when it holds the symbol, else from ${WT}/symbols.json; work out the callers of a symbol neither table holds (one in a file no listed toolset covers) from the code itself.`
      const d = await step(`${id} ${b.id} derive`, 'Build',
        `${H('plan')}\n\nFor brief ${b.id}, derive what its changes reach. Change nothing.\nSymbols removed or with a changed signature:\n${ys.map((y) => `- ${y.name} (${y.op})`).join('\n')}\n${from} Return in callSites the repository paths of the files declaring those callers (found with the toolset's lookup tool, or by reading and searching the code in ${I.worktree}), and in goldenFiles the golden files the tests of those call sites' packages compare output against.`, S.derive)
      if (!good(d)) return { ...p, ok: false, problem: `brief ${b.id}: derive step failed${d && d.problem ? ': ' + d.problem : ''}` }
      briefs.push({ ...b, derived: { callSites: d.callSites, goldenFiles: d.goldenFiles } })
    }
    return { ...p, briefs }
  }
  // with a change contract the plan has exactly one wave 0 brief and it runs first; without one it has none
  const wave0 = (p, contract) => {
    const zero = p.briefs.filter((b) => b.wave === 0)
    if (contract) return zero.length === 1 ? p : { ...p, ok: false, problem: 'the task has a change contract but no single wave 0 brief' }
    return zero.length ? { ...p, ok: false, problem: `a task with no change contract has no wave 0; the plan gave ${zero[0].id} wave 0` } : p
  }
  // the files a brief may change: its bounds and what they reach
  const filesOf = (b) => [...b.bounds.files, ...b.bounds.helperFiles, ...((b.derived && b.derived.callSites) || []), ...((b.derived && b.derived.goldenFiles) || [])]
  // a wave's commits by brief: a commit goes to the brief its Brief line names, marked outside with the files it touches beyond that brief's files; one with no Brief line goes, marked stray, to the one brief whose files hold all its files; any other is left unassigned and listed as loose against each brief owning one of its files, or against every brief of the wave when none does
  const assignCommits = (commits, waveBriefs) => {
    const byBrief = {}
    const unassigned = []
    const loose = {}
    const put = (bid, hash, stray, outside = [], files = []) => { (byBrief[bid] = byBrief[bid] || []).push({ hash, stray, outside, files }) }
    for (const c of commits) {
      if (c.brief) {
        const owner = waveBriefs.find((b) => b.id === c.brief)
        if (owner) { const fs = filesOf(owner); put(c.brief, c.hash, false, c.files.filter((f) => !fs.includes(f)), c.files) } else unassigned.push(c.hash)
        continue
      }
      const owners = waveBriefs.filter((b) => { const fs = filesOf(b); return c.files.every((f) => fs.includes(f)) })
      if (owners.length === 1) { put(owners[0].id, c.hash, true, [], c.files); continue }
      unassigned.push(c.hash)
      const touching = waveBriefs.filter((b) => { const fs = filesOf(b); return c.files.some((f) => fs.includes(f)) })
      for (const b of (touching.length ? touching : waveBriefs)) (loose[b.id] = loose[b.id] || []).push(c.hash)
    }
    return { byBrief, unassigned, loose }
  }
  // in buildTaskIn: the files each other brief of b's wave owns, for fileDrift
  const othersOf = (b, waveBriefs) => waveBriefs.filter((o) => o.id !== b.id).map((o) => ({ id: o.id, files: filesOf(o) }))

  // in buildTaskIn: a verdict's drift; a brief whose gate didn't run still lists its file drift
  const verdictDrift = (b, mine, loose, waveBriefs, gate) => (gate && gate.drift) || { ...fileDrift(mine, othersOf(b, waveBriefs), loose), symbols: [], symbolsNotChecked: 'the gate did not run' }

  // two briefs of a wave that would change the same file go to different waves: the later one moves to a new wave straight after, and is checked again there
  const splitWaves = (p) => {
    const sorted = [...p.briefs].sort((a, b) => a.wave - b.wave)
    const groups = []
    for (const b of sorted) {
      const g = groups[groups.length - 1]
      if (g && g.wave === b.wave) g.briefs.push(b); else groups.push({ wave: b.wave, briefs: [b] })
    }
    for (let i = 0; i < groups.length; i++) {
      if (groups[i].wave === 0) continue
      const kept = [], moved = []
      const taken = new Set()
      for (const b of groups[i].briefs) {
        const fs = filesOf(b)
        if (fs.some((f) => taken.has(f))) moved.push(b)
        else { kept.push(b); fs.forEach((f) => taken.add(f)) }
      }
      groups[i].briefs = kept
      if (moved.length) groups.splice(i + 1, 0, { wave: groups[i].wave, briefs: moved })
    }
    let n = 0
    const briefs = []
    for (const g of groups) {
      const w = g.wave === 0 ? 0 : ++n
      for (const b of g.briefs) briefs.push({ ...b, wave: w })
    }
    return { ...p, briefs }
  }
  // the planning pipeline of the plan, fix plan and revision re-plan: planner, coverage, normalise, derive, the caller's checks, splitWaves, then the planner's run log line, which carries the coverage when the task has a change contract
  const planBriefs = async ({ head, prompt, label, contract, coverageLabel, coverageFailed, freshPath, check, finish, round, what }) => {
    let p = await A(prompt, { label, phase: 'Build', agentType: 'foreman:planner', schema: S.plan })
    const coverage = { uncovered: [], unknown: [], notFound: '' }
    if (good(p) && contract) {
      const cov = await step(coverageLabel, 'Build',
        `${head}\n\nFor each brief below, run mason toolset ${I.product} <its files>. Return in uncovered the IDs of the briefs whose output's toolset is null, and in unknown each brief whose command fails, with its id and, in why, the command's error.\n${p.briefs.map((b) => `- ${b.id}: ${((b.bounds && b.bounds.files) || []).join(' ')}`).join('\n')}`, S.coverage)
      if (good(cov)) {
        coverage.uncovered = cov.uncovered
        coverage.unknown = (cov.unknown || []).filter((u) => p.briefs.some((b) => b.id === u.id))
        for (const u of coverage.unknown) log(`${id}: brief ${u.id}: its coverage could not be found (${u.why}); it keeps its symbols and its call sites are worked out from the code`)
      }
      else {
        coverage.notFound = `the coverage step failed${cov && cov.problem ? ': ' + cov.problem : ''}`
        if (coverageFailed) log(coverageFailed)
      }
    }
    if (good(p)) p = normalise(p, contract)
    if (good(p)) p = await derive(p, freshPath, coverage)
    if (good(p) && check) p = check(p)
    if (good(p)) p = splitWaves(p)
    if (good(p) && finish) p = finish(p)
    planLine(round, what, p, label, contract ? coverage : null)
    await flushLog()
    return p
  }
  // the task's count of 'contract wrong' reports, saved before the planner is called
  let cwCount = s.contractWrong || 0
  // a count the planner hasn't answered stands only when a saved failure's report set the flag: a pass before the flag counted any text
  const savedFailed = [...(s.failed || []), ...(s.rounds || []).flatMap((x) => (x.fixWaves && x.fixWaves.failed) || [])]
  if (cwCount && !(s.contractActions || []).length && !savedFailed.some((x) => contractWrongOf(x.result))) cwCount = 0
  let cwActions = [...(s.contractActions || [])]
  // the revision a resumed run holds, or null: saved is the lists of its re-plan and waves, which stand only once it was replanned
  const revisionFrom = (r) => {
    if (!r) return null
    const { plan, round, id, report, why, state, redrafted } = r
    const held = state === REVISION_STATE.replanned ? r : {}
    return { plan, round, id, report, why, state, redrafted: !!redrafted, saved: { briefs: held.briefs || [], passed: held.passed || [], implemented: held.implemented || [], failed: held.failed || [] } }
  }
  // the task's one change contract revision after a 'contract wrong' report: {plan, round, id, report, why, state, redrafted, saved}, or null
  let revision = revisionFrom(s.revision)
  const saveCw = () => {
    const { saved, ...kept } = revision || {}
    return record(`${TF}/contract-wrong`, { task: id }, { ok: true, problem: '', count: cwCount, actions: cwActions, ...(revision ? { revision: kept } : {}) }, 'Build')
  }
  // runs the waves of briefs in folder: what a run saved there is in resume (passed, implemented, failed); label goes before each step label
  // runWaves builds the briefs wave by wave; round is 0 for the waves stage and n for fix round n; revised is true only for a change contract revision's waves, and marks their run log lines. Each brief's run log line is added and flushed when its result is saved.
  const runWaves = async (briefs0, folder, label, resume, round, revised) => {
    const briefRs = {}
    const out = await runWavesIn(briefs0, folder, label, resume, round, briefRs, revised)
    for (const r of Object.values(briefRs)) if (r) { T.decisions.push(...(r.decisions || [])); T.contradicts.push(...(r.contradicts || [])) }
    return out
  }
  const runWavesIn = async (briefs0, folder, label, resume, round, briefRs, revised) => {
  const briefs = [...briefs0].sort((a, b) => a.wave - b.wave)
  const wavesOut = { ok: true, problem: '', briefs: [] }
  // the implementer's prompt: the brief's text, then its bounds, its one test command, the contract-wrong exit and the commit line
  const implPrompt = (b) => {
    const bd = b.bounds || EMPTY_BOUNDS
    const list = (a) => (a || []).join(', ') || 'none'
    const bounds = bd.symbols.length
      ? `Bounds: the symbols you may touch, each with its one operation:\n${bd.symbols.map((y) => `- ${y.name} (${y.op})`).join('\n')}\nFiles where you may add new unexported helpers: ${list(bd.helperFiles)}\nPackages you may move (both folders of each move, source and destination): ${list(bd.packages)}\nFiles you may change: ${list(bd.files)}`
      : `Bounds (files only): the files you may change: ${list(bd.files)}`
    const dv = b.derived ? [...(b.derived.callSites || []), ...(b.derived.goldenFiles || [])] : []
    const derived = dv.length ? `\nDerived from your bounds (call sites and golden files your changes reach; you may change them too): ${dv.join(', ')}` : ''
    const commit = `\nCommit only your own files, with git commit --only -- <your files>, never a bare git commit: the briefs of your wave share this worktree and its index. Retry when the index is locked.`
    const checks = `\nYour one test command replaces the repo's pre-commit test run; of the pre-commit checks run only format and lint on your own files. A failure that names only files outside your bounds is not yours to fix: report it, don't work around it. Your bounds guide the work: a change the brief needs outside them, when the change contract fits the code, is made and listed in your report's departures.${b.wave === 0 ? ' This is wave 0: commit your tests even though they fail.' : ''}`
    const tail = `${bounds}${derived}\nThese lines override the brief's own bounds, test and wave fields.\nTest command (your one test command; run no other test and no slow test): ${b.test}${checks}${commit}\nContract wrong: if the change contract doesn't fit the code, stop. Don't work around it. Commit what passes and return contractWrong true, with what in the change contract doesn't fit in contractWrongWhy. Otherwise return contractWrong false: a problem in this brief's own text or test, with a change contract that fits, goes in departures.\nCommits: end every commit message with the line Brief: ${b.id}, before the trailer lines.`
    return (planSaved && !b.inline
      ? `${HEAD(folder)}\n\nImplement step brief ${b.id} of task ${id}, in ${I.worktree}, on branch ${I.branch}. Commit locally as you go. Its text is the brief field of the entry whose id is ${b.id} in ${TF}/plan/output.json; read it with jq -r '.briefs[] | select(.id == "${b.id}") | .brief' ${TF}/plan/output.json and follow it as your whole brief.`
      : `${HEAD(folder)}\n\nImplement this step brief of task ${id}, in ${I.worktree}, on branch ${I.branch}. Commit locally as you go.\n\n${b.brief}`) + `\n\n${tail}`
  }

  // a file's folder, empty for a file at the repository's root
  const dirOf = (f) => (f.includes('/') ? f.slice(0, f.lastIndexOf('/')) : '')
  // sorts a command step's failures for one brief: a failure naming no file, or any of the brief's own files (or a file in a folder holding one), is counted; one whose files are all other wave briefs' files is deferred (the brief is gated again on the wave's final commit); any other (it names files, none the brief's own, not all other briefs') is logged only, left to the wave's full test suite
  // a file counts as the brief's own when it is one of its files, or another file (a package's test file, say) in a folder holding one of its files that no other wave brief owns
  const sortFailures = (failures, own, others) => {
    const sorted = { counted: [], deferred: [], logged: [] }
    const dirs = new Set(own.map(dirOf))
    const isOwn = (x) => own.includes(x) || (!others.includes(x) && dirs.has(dirOf(x)))
    for (const f of failures) {
      const files = f.files || []
      if (!files.length || files.some(isOwn)) sorted.counted.push(f)
      else if (files.every((x) => others.includes(x))) sorted.deferred.push(f)
      else sorted.logged.push(f)
    }
    return sorted
  }
  // a null result means the implementer stopped at its turn cap or ended without its report; the two can't be told apart
  const fallbackReport = (mine) => ({ ok: false, problem: mine.length ? `no report: the implementer stopped without one; its commits, from git: ${mine.map((c) => c.hash).join(', ')}` : 'no report: the implementer stopped without one, and the brief made no commits', writtenBy: 'build', commits: mine.map((c) => c.hash), departures: [], choices: [] })
  // the gate's steps as a list for a prompt
  const gateText = (v) => {
    const steps = (v.gate && v.gate.steps) || []
    return steps.length ? steps.map((x) => `- ${x.step}: ${x.result} ${x.problem || ''}`).join('\n') : 'none: the gate did not run'
  }
  // the last gate step that failed, its problem; the report's problem when no step failed
  const lastGateOutput = (v) => {
    const f = ((v.gate && v.gate.steps) || []).filter((x) => x.result === 'failed')
    return f.length ? f[f.length - 1].problem : ((v.r && v.r.problem) || '')
  }
  // the reason a task blocks when a brief can't be built
  const unbuildable = (b, v, why) => `${id}: unbuildable: brief ${b.id} failed after its restart; last gate output: ${lastGateOutput(v)}; planner: ${why}`
  // a failed brief's one re-cut: the planner gets the brief, the gate's output, the old diff and the last report
  const recutPrompt = (b, v, waveStartHead) => {
    const text = (planSaved && !b.inline) ? `Its text is the brief field of the entry whose id is ${b.id} in ${TF}/plan/output.json; read it with jq -r '.briefs[] | select(.id == "${b.id}") | .brief' ${TF}/plan/output.json.` : `Its text:\n${b.brief}`
    const bd = b.bounds || EMPTY_BOUNDS
    return `${HEAD(folder)}\n\nBrief ${b.id} of task ${id} failed after its one restart. ${text}\nIts test command: ${b.test}\nIts bounds: ${JSON.stringify(bd)}\nWhat failed: ${v.r.problem}\nThe gate's output:\n${gateText(v)}\nThe old diff: git -C ${I.worktree} log -p <range> ^${waveStartHead} -- ${filesOf(b).join(' ')}, run for each of the ranges ${ownRanges(T.spans).join(' ')} in turn\nIts last report:\n${JSON.stringify(v.r)}\n\nRe-cut it once. Return cut true with a brief that passes (the same id ${b.id} and wave ${b.wave}; one fast test command, no slow tag; files that no other brief of the wave owns) and the reason, or cut false and the reason when no cut would pass.`
  }
  // a brief whose implementer reported 'contract wrong': the planner gets the report, the brief, the change contract's ID and the old diff
  const misfitPrompt = (b, v, waveStartHead) => {
    const text = (planSaved && !b.inline) ? `Its text is the brief field of the entry whose id is ${b.id} in ${TF}/plan/output.json; read it with jq -r '.briefs[] | select(.id == "${b.id}") | .brief' ${TF}/plan/output.json.` : `Its text:\n${b.brief}`
    const bd = b.bounds || EMPTY_BOUNDS
    const report = contractWrongOf(v.r) || (v.r && v.r.problem) || ''
    return `${HEAD(folder)}\n\nThe implementer of brief ${b.id} of task ${id} reported that the change contract doesn't fit the code. ${text}\nIts test command: ${b.test}\nIts bounds: ${JSON.stringify(bd)}\nThe change contract: ${contractID || 'none'}\nThe report: ${report}\nThe old diff: git -C ${I.worktree} log -p <range> ^${waveStartHead} -- ${filesOf(b).join(' ')}, run for each of the ranges ${ownRanges(T.spans).join(' ')} in turn\n\nRe-cut the brief so it fits the change contract as it stands. Return action 'recut' with a brief (the same id ${b.id} and wave ${b.wave}; one fast test command, no slow tag; files that no other brief of the wave owns) and the reason. When no brief can fit the contract, return action 'revise' and the reason: the contract itself needs revising.`
  }
  // a failed brief's one restart: its prompt, then what failed, the gate's output, its commits and the diff to read, and its report
  const restartPrompt = (b, v, waveStartHead) => {
    const hashes = v.mine.map((c) => c.hash).join(', ') || 'none'
    const report = v.r && v.r.writtenBy === 'build' ? "Its report (written by the build from git, not by the implementer):" : 'Its report:'
    return `${implPrompt(b)}\n\nRestart: this brief's first attempt failed and you are its one restart, in a fresh context. Don't redo what is already committed; fix only what failed.\nWhat failed: ${v.r.problem}\nThe gate's output:\n${gateText(v)}\nThe first attempt's commits, on the branch: ${hashes}; read its diff with git -C ${I.worktree} log -p <range> ^${waveStartHead} -- ${filesOf(b).join(' ')}, run for each of the ranges ${ownRanges(T.spans).join(' ')} in turn\n${report}\n${JSON.stringify(v.r)}`
  }
  // a brief's gate, on a throwaway checkout of its last commit (never the shared worktree, where other briefs may still be writing): the steps of GATE_STEPS in order, stopping at the first that fails, and the checkout removed when the gate ends. loose is assignCommits' loose for it ([] on a regate). The api step runs after GATE_STEPS on a gate (not a regate) whenever the checkout succeeded and the fixers didn't fail; it is not one of the gate's steps and is logged as `${id}: brief ${b.id} gate api: listed N symbols` or `... gate api: not checked: <why>`. Every return carries drift; on a failed checkout or fixers, symbolsNotChecked is 'the gate stopped before the symbol comparison'
  const runGate = async (b, w, commit, waveStart, mine, loose, waveBriefs, tag) => {
    const fd = fileDrift(mine, othersOf(b, waveBriefs), loose)
    const dir = `${I.worktree}-gate-${id}-${b.id}`
    const steps = []
    let own = [...filesOf(b), ...mine.flatMap((c) => c.files || [])]
    const others = waveBriefs.filter((o) => o.id !== b.id).flatMap(filesOf)
    let deferredAny = false
    let symbols = []
    let symbolsNotChecked = tag === 'gate' ? 'the gate stopped before the symbol comparison' : ''
    let fixerCommit = ''
    let fixerKept = []
    let fixerDropped = []
    let early = ''
    // the problem a command step's failures leave once the uncounted ones are logged and set aside; empty when none is counted
    const judge = (name, failures) => {
      const sorted = sortFailures(failures.length ? failures : [{ files: [], text: 'no failure reported' }], own, others)
      for (const f of [...sorted.deferred, ...sorted.logged]) log(`${id}: brief ${b.id} ${tag} ${name}: not counted: ${f.text}`)
      if (sorted.deferred.length) deferredAny = true
      return sorted.counted.length ? `${name} failed: ${sorted.counted.map((f) => f.text).join('; ')}` : ''
    }
    const co = await step(`${id} ${label}${b.id} ${tag} checkout`, 'Build',
      `${HEAD(folder)}\n\nRun these commands in order: git -C ${I.worktree} worktree remove --force ${dir} 2>/dev/null; git -C ${I.worktree} worktree prune; rm -rf ${dir} (they clear a checkout a stopped run left behind; they may print nothing), then git -C ${I.worktree} worktree add --detach ${dir} ${commit}\nThen run mason toolset ${I.product} ${filesOf(b).join(' ')} and return each entry of its tools list as {name, role, command} in tools (an empty list when its toolset is null). Change nothing else.`, S.gateCheckout)
    if (!good(co)) return { ok: false, problem: `gate checkout failed${co && co.problem ? ': ' + co.problem : ''}`, steps, regate: false, drift: { ...fd, symbols, symbolsNotChecked }, fixerCommit, fixerKept, fixerDropped }
    const tool = (name) => co.tools.find((t) => t.name === name && t.role === 'gate')
    const result = (name, result, problem) => {
      steps.push({ step: name, result, problem })
      log(`${id}: brief ${b.id} ${tag} ${name}: ${result === 'passed' ? 'passed' : result === 'skipped' ? 'skipped: no toolset command' : 'failed: ' + problem}`)
      return result !== 'failed'
    }
    const command = async (name, cmd) => {
      const r = await step(`${id} ${label}${b.id} ${tag} ${name}`, 'Build',
        `${HEAD(folder)}\n\nIn ${dir}, a throwaway checkout of commit ${commit} (never in ${I.worktree}, where other briefs may still be writing), run this command with sh -c: ${cmd}\nReturn passed (true when it exits 0) and failures, one per failure it reports, each with files (the repository-relative paths it names, empty when none) and text (one or two lines). Change nothing.`, S.gateStep)
      if (!good(r)) return result(name, 'failed', `${name} failed${r && r.problem ? ': ' + r.problem : ''}`)
      const problem = r.passed ? '' : judge(name, r.failures)
      return result(name, problem ? 'failed' : 'passed', problem)
    }
    try {
      // fixers run once, on the gate (never a regate), before the first gate step; only the changes to this brief's own files and the files generated from them (those no other wave brief owns) are committed and put on the run's branch
      const fixers = (co.tools || []).filter((t) => t.role === 'fixer')
      if (tag === 'gate' && fixers.length) {
        const fx = await step(`${id} ${label}${b.id} gate fixers`, 'Build',
          `${HEAD(folder)}\n\nIn ${dir}, a throwaway checkout of commit ${commit}, run each fixer below with sh -c, in order:\n${fixers.map((t) => `- ${t.name}: ${t.command}`).join('\n')}\nThen run git -C ${dir} status --porcelain and return changed: every path it lists. Change nothing else.`,
          obj({ changed: STRS }, ['changed']))
        if (!good(fx)) early = `fixers failed${fx && fx.problem ? ': ' + fx.problem : ''}`
        else {
          // kept: a file no other wave brief owns that is the brief's own, or generated from its files: in a folder holding one of them, or go.mod or go.sum (a changed import moves them); any other change is discarded and logged
          const ownDirs = new Set(own.map(dirOf))
          const generated = (f) => !others.includes(f) && (own.includes(f) || ownDirs.has(dirOf(f)) || f === 'go.mod' || f === 'go.sum')
          fixerKept = fx.changed.filter(generated)
          fixerDropped = fx.changed.filter((f) => !generated(f))
          if (fx.changed.length) {
            // safe on the shared worktree: gates run one at a time, after every implementer of the wave has returned, so nothing else is writing to it
            const fc = await step(`${id} ${label}${b.id} gate fixer commit`, 'Build',
              `${HEAD(folder)}\n\nIn ${dir}:\nDiscard these: ${fixerDropped.join(' ') || 'none'} (git -C ${dir} checkout -- <file> for a tracked file, rm for an untracked one).\nCommit these files: ${fixerKept.join(' ') || 'none'} with git -C ${dir} add -A -- <files> and git -C ${dir} commit, the message being the line 'Apply fixers', a blank line, the line 'Brief: ${b.id}', then the trailer lines (${trailer}; none when it is 'none').\nThen in ${I.worktree}, on ${I.branch}, run git cherry-pick <that commit>; if it fails because the pick is empty (another brief's fixers already made the same change), run git cherry-pick --skip and return hash ''; if it fails for any other reason, run git cherry-pick --abort and return ok false with the error. With nothing to commit, commit nothing and return hash ''.\nReturn hash, the commit's hash on ${I.branch}.`,
              obj({ hash: STR }, ['hash']))
            if (!good(fc)) early = `fixer commit failed${fc && fc.problem ? ': ' + fc.problem : ''}`
            else fixerCommit = fc.hash
          }
          if (!early) {
            log(`${id}: brief ${b.id} fixers: committed ${fixerKept.join(', ') || 'nothing'}; left out ${fixerDropped.join(', ') || 'nothing'}`)
            own = [...own, ...fixerKept]
          }
        }
      }
      for (const name of early ? [] : GATE_STEPS) {
        let ok
        if (name === 'test' && w === 0) {
          // wave 0 passes only when its tests build and all fail
          let problem = ''
          const w0 = await step(`${id} ${label}${b.id} wave 0 check`, 'Build',
            `${HEAD(folder)}\n\nRun the brief's test command in ${dir}: ${b.test}\nReturn builds (whether the tests build), ran (how many tests ran) and passed (the names of those that passed). Change nothing.`,
            obj({ builds: { type: 'boolean' }, ran: { type: 'number' }, passed: STRS }, ['builds', 'ran', 'passed']))
          if (!good(w0)) problem = `wave 0 check failed${w0 && w0.problem ? ': ' + w0.problem : ''}`
          else if (!w0.builds) problem = "wave 0's tests don't build"
          else if (!(w0.ran > 0)) problem = "wave 0's test command ran no tests"
          else if (w0.passed.length) problem = w0.passed.map((n) => `wave 0's test ${n} passes`).join('; ')
          ok = result(name, problem ? 'failed' : 'passed', problem)
        } else {
          const t = tool(name)
          // the toolset's test command runs when there is one (the whole fast suite), the brief's own only without a toolset: a deliberate cost, one full run per brief and wave, left for the toolset task to scope to the brief's packages
          const cmd = t ? t.command : name === 'test' ? b.test : ''
          ok = cmd ? await command(name, cmd) : result(name, 'skipped', '')
        }
        if (!ok) break
      }
      // the symbol comparison only lists drift: it runs whether or not a step failed and never fails the gate
      if (tag === 'gate' && !early) {
        const cmd = tool('api') ? tool('api').command : ''
        if (!cmd) symbolsNotChecked = 'no toolset gives its files a symbol comparison'
        else {
          const touched = [...new Set([...mine.flatMap((c) => c.files || []), ...fixerKept])]
          const r = await step(`${id} ${label}${b.id} ${tag} api`, 'Build',
            `${HEAD(folder)}\n\nThe api step compares exported symbols at the wave's start with those in the gate checkout. Run these in order, and never in ${I.worktree}:\n1. Run git -C ${I.worktree} worktree remove --force ${dir}-start 2>/dev/null; git -C ${I.worktree} worktree prune; rm -rf ${dir}-start (they clear one a stopped run left behind), then git -C ${I.worktree} worktree add --detach ${dir}-start ${waveStart}, run this command there with sh -c, saving its stdout to ${dir}-start.json, then run git -C ${I.worktree} worktree remove --force ${dir}-start: ${cmd}\n2. Run the same command in ${dir} with sh -c, saving its stdout to ${dir}.json.\n3. Run mason symbols diff ${dir}-start.json ${dir}.json\n4. Delete both json files.\nReturn passed (true when every command exited 0), failures (each with files and text, when a command failed) and changed: each exported (public) symbol the diff lists as added, removed, or changed with a different signature (not one whose source hash alone changed), with name as the diff gives it and file, the repository path of the file declaring it (for a removed one, in the start checkout), and how: 'added' or 'removed' for one the diff lists so, and 'signature' for one it lists as changed in its signature ('signature' or 'signature and source').`, S.apiStep)
          if (!good(r)) symbolsNotChecked = `api failed${r && r.problem ? ': ' + r.problem : ''}`
          else if (!r.passed) symbolsNotChecked = r.failures.map((f) => f.text).join('; ') || 'the symbol comparison failed and named no failure'
          else {
            symbols = symbolDrift(b.bounds.symbols, b.bounds.packages, r.changed, touched)
            symbolsNotChecked = ''
          }
        }
        log(`${id}: brief ${b.id} gate api: ${symbolsNotChecked ? 'not checked: ' + symbolsNotChecked : `listed ${symbols.length} symbols`}`)
      }
    } finally {
      await step(`${id} ${label}${b.id} ${tag} cleanup`, 'Build',
        `${HEAD(folder)}\n\nRun exactly this command: git -C ${I.worktree} worktree remove --force ${dir}\nChange nothing else.`)
    }
    const failed = steps.find((x) => x.result === 'failed')
    const regate = tag === 'gate' && deferredAny
    const fixed = { fixerCommit, fixerKept, fixerDropped }
    const drift = { ...fd, symbols, symbolsNotChecked }
    if (early) return { ok: false, problem: early, steps, regate: false, drift, ...fixed }
    return failed ? { ok: false, problem: failed.problem, steps, regate, drift, ...fixed } : { ok: true, problem: '', steps, regate, drift, ...fixed }
  }
  const waveNums = [...new Set(briefs.map((b) => b.wave))]
  let pick = null
  // a brief's verdict on one attempt, the first or its restart: the change contract fits, the gate passes, the report is ok; with no report (r0 null) the build's report from git stands in
  const judgeBrief = async (b, r00, mine, w, start, waveBriefs, loose) => {
    const r0 = r00 && r00.agentFailed ? null : r00
    const cw = r0 && r0.ok ? contractWrongOf(r0) : ''
    let problem = cw ? `contract wrong: ${cw}` : ''
    let gate = null
    let gateCommit = ''
    if (!problem && r0 && r0.ok) {
      gateCommit = mine.length ? mine[mine.length - 1].hash : start.head
      gate = await runGate(b, w, gateCommit, start.head, mine, loose || [], waveBriefs, 'gate')
      if (!gate.ok) problem = gate.problem
    }
    if (!r0) log(`${id}: brief ${b.id}: no report; fallback report written from git`)
    const r = problem ? { ...r0, ok: false, problem } : (r0 || fallbackReport(mine))
    return { b, r, mine, regate: !!(good(r) && gate && gate.ok && gate.regate), gate, gateCommit, drift: verdictDrift(b, mine, loose || [], waveBriefs, gate), restarts: 0, waveStart: start.head, contractWrong: !!cw, noReport: !r0, hitCap: hitCap(r00) }
  }
  // the task stops here: a brief failed after its restart and the planner could not cut one that passes
  const blockUnbuildable = async (b, v, why) => {
    const blocked = makeBlock(id, unbuildable(b, v, why), '', [], 'blocked', 'unbuildable')
    await recordBlock(`${TF}/block`, blocked)
    log(`${id}: blocked: ${blocked.reason}`)
    return { blocked }
  }
  // the commits of a wave from git, from its start head
  const listWaveCommits = (label, w, start) => step(label, 'Build',
    `${HEAD(folder)}\n\nList the commits of wave ${w}: in ${I.worktree}, run git log --reverse --name-only --format='%x01%H%x02%B%x03' <range> ^${start.head} for each range below in turn, joining the lists in that order.\nRanges: ${ownRanges(T.spans).join(' ')}\nFor each commit return its hash, its brief (the value of the last line of its message that reads Brief: <id>, or an empty string when it has none) and the files it touches. Change nothing.`,
    obj({ commits: { type: 'array', items: { type: 'object', properties: { hash: STR, brief: STR, files: STRS }, required: ['hash', 'brief', 'files'] } } }, ['commits']))
  for (const w of waveNums) {
    const waveBriefs = briefs.filter((b) => b.wave === w)
    const built = waveBriefs.filter((b) => !resume.passed.includes(b.id))
    const prior = (b) => resume.implemented.find((x) => x.id === b.id && x.waveStart)
    // a saved failed brief (not a contract-wrong one, which a re-run builds again) is restarted, or failed for good when it has used its restart
    const failedOf = (b) => resume.failed.find((x) => x.id === b.id && x.waveStart && !/^contract wrong:/.test(x.problem))
    // a saved 'contract wrong' failure whose report set the flag, counted once with no re-cut made yet: the planner is asked again without counting again
    const cwOf = (b) => planSaved && s.contractWrong === 1 && !(s.contractActions || []).includes('recut') ? resume.failed.find((x) => x.id === b.id && x.waveStart && contractWrongOf(x.result)) : undefined
    const startOf = (b) => prior(b) || failedOf(b) || cwOf(b)
    const modelOf = (b) => w === 0 ? 'sonnet' : (b.model === 'haiku' || b.model === 'sonnet' ? b.model : 'sonnet')
    let start = null
    if (built.length && built.some(startOf)) start = { ok: true, problem: '', head: startOf(built.find(startOf)).waveStart }
    else if (built.length) {
      start = await step(`${id} ${label}wave ${w} start`, 'Build', `${HEAD(folder)}\n\nRun git rev-parse HEAD in ${I.worktree} and return it as head. Change nothing.`, obj({ head: STR }, ['head']))
      if (!good(start)) { wavesOut.ok = false; wavesOut.problem = `wave ${w}: start step failed${start && start.problem ? ': ' + start.problem : ''}`; break }
    }
    const results = await Promise.all(waveBriefs.map(async (b) => {
      if (resume.passed.includes(b.id)) {
        log(`${id}: brief ${b.id} gate passed; not built again`)
        wavesOut.briefs.push({ id: b.id, skipped: 'gate passed' })
        return { b, r: { ok: true, problem: '' }, skipped: true }
      }
      const was = prior(b)
      if (was) {
        log(`${id}: brief ${b.id} implemented; not built again`)
        return { b, r0: was.result }
      }
      const cws = cwOf(b)
      if (cws) return { b, cwSaved: cws }
      const fe = failedOf(b)
      if (fe && fe.restarts >= 1) {
        log(`${id}: brief ${b.id} failed after its restart; not restarted again`)
        return { b, exhausted: fe }
      }
      if (fe) return { b, saved: fe }
      const model = modelOf(b)
      const r0 = await A(implPrompt(b),
        { label: `${id} ${label}${b.id}`, phase: 'Build', model, agentType: 'foreman:implementer', schema: S.impl })
      await record(`${folder}/briefs/${b.id}`, { id: b.id, wave: b.wave, title: b.title }, { ok: !!good(r0), problem: good(r0) ? '' : (r0 ? r0.problem : 'implementer failed'), gatePassed: false, implemented: !!good(r0), waveStart: start.head, result: r0 }, 'Build')
      return { b, r0 }
    }))
    // the wave's commits come from git, not from what the implementers reported
    let assigned = { byBrief: {}, unassigned: [], loose: {} }
    if (built.length) {
      const cs = await listWaveCommits(`${id} ${label}wave ${w} commits`, w, start)
      if (!good(cs)) { wavesOut.ok = false; wavesOut.problem = `wave ${w}: commits step failed${cs && cs.problem ? ': ' + cs.problem : ''}`; break }
      await record(`${folder}/wave-${w}`, { wave: w, start: start.head }, cs, 'Build')
      assigned = assignCommits(cs.commits, built)
      assigned.unassigned.forEach((h) => log(`${id}: wave ${w}: commit ${h} belongs to no brief`))
    }
    const verdicts = []
    let sendBack = null
    // a brief's output record, from its verdict and, for a regate, what the regate changed
    const briefOut = (x, extra) => ({ waveStart: x.waveStart, restarts: x.restarts, recuts: x.recuts || 0, ok: !!good(x.r), problem: good(x.r) ? '' : (x.r ? x.r.problem : 'implementer failed'), gatePassed: !!good(x.r), gate: x.gate ? x.gate.steps : [], gateCommit: x.gateCommit, commits: x.mine.map((c) => c.hash), drift: x.drift, fixerCommit: x.gate ? x.gate.fixerCommit || '' : '', fixerKept: x.gate ? x.gate.fixerKept || [] : [], fixerDropped: x.gate ? x.gate.fixerDropped || [] : [], result: x.r, ...extra })
    // saveBrief saves a brief's output and keeps its run log line, a later save of the same brief replacing the earlier one
    // saveBrief records the brief's result and adds its run log line, with the decisions and contradictions it reported, flushed at once
    const saveBrief = async (x, extra) => {
      const e = extra || {}
      const o = briefOut(x, e)
      logLine({ kind: 'brief', task: id, round, ...(revised ? { revision: true, what: 'revision' } : {}), id: x.b.id, wave: x.b.wave, title: x.b.title, model: modelOf(x.b), bounds: x.b.bounds, commits: o.commits, gate: o.gate, regate: e.regate || [], restarts: o.restarts, recuts: o.recuts, drift: o.drift, noReport: !!x.noReport, hitCap: hitCap(x.r) || !!x.hitCap, ended: e.regatePending ? 'regate pending' : good(x.r) ? 'gate passed' : o.problem, decisions: (x.r && x.r.decisions) || [], contradicts: (x.r && x.r.contradicts) || [], cost: { model: modelOf(x.b), agents: 1 + o.restarts + o.recuts } }, [`${id} ${label}${x.b.id}`, `${id} ${label}${x.b.id} restart`, `${id} ${label}${x.b.id} recut implement`])
      briefRs[x.b.id] = x.r
      const out = await record(`${folder}/briefs/${x.b.id}`, { id: x.b.id, wave: x.b.wave, title: x.b.title }, o, 'Build')
      await flushLog()
      return out
    }
    // a re-cut brief from the planner, checked: its test is one non-empty fast command; returns the brief to build, or why not
    const checkCut = (b, nb, reason) => {
      if (!nb || !nb.test || !String(nb.test).trim()) return { why: `${reason}; the re-cut brief has no test command` }
      const slow = slowTag(nb.test)
      if (slow) return { why: `${reason}; the re-cut brief's test: ${slow}` }
      // a re-cut of a task with no change contract is bounded by files alone, as normalise bounds a plan's briefs
      const nb2 = contractID || !nb.bounds ? nb : { ...nb, bounds: { ...EMPTY_BOUNDS, ...nb.bounds, symbols: [], helperFiles: [], packages: [] } }
      return { b2: { ...b, ...nb2, id: b.id, wave: b.wave, model: nb2.model || b.model, derived: b.derived, inline: true } }
    }
    // a re-cut brief's call sites and golden files: the first cut's, and those of each symbol the re-cut removes or re-signs that the first cut's bounds didn't, worked out from the code as it stands, for a re-cut of covered code too (the symbol tables predate the task's waves; today such a symbol gets none); a failed step leaves it the first cut's, logged; a re-cut of a task with no change contract derives nothing, as today
    const recutDerive = async (b, b2) => {
      const had = (y) => ((b.bounds && b.bounds.symbols) || []).some((x) => x.name === y.name && x.op === y.op)
      const ys = contractID ? ((b2.bounds && b2.bounds.symbols) || []).filter((y) => (y.op === 'remove' || y.op === 'change signature') && !had(y)) : []
      const d0 = { callSites: [], goldenFiles: [], ...(b.derived || {}) }
      if (!ys.length) return { ...b2, derived: d0 }
      const d = await step(`${id} ${label}${b.id} recut derive`, 'Build',
        `${HEAD(folder)}\n\nFor re-cut brief ${b.id}, derive what its changes reach. Change nothing.\nSymbols removed or with a changed signature:\n${ys.map((y) => `- ${y.name} (${y.op})`).join('\n')}\nWork out each symbol's callers from the code itself in ${I.worktree}, as it stands: the symbol tables predate this task's waves. Return in callSites the repository paths of the files declaring those callers, and in goldenFiles the golden files the tests of those call sites' packages compare output against.`, S.derive)
      if (!good(d)) {
        log(`${id}: brief ${b.id} re-cut derive step failed; it keeps the first cut's call sites`)
        return { ...b2, derived: d0 }
      }
      const union = (a, c) => [...new Set([...a, ...(c || [])])]
      return { ...b2, derived: { callSites: union(d0.callSites, d.callSites), goldenFiles: union(d0.goldenFiles, d.goldenFiles) } }
    }
    // builds a re-cut brief inline with a new implementer, its call sites derived again first, judges it against the wave's briefs with the re-cut in place of the first cut, and records it; restarts and recuts are what the brief keeps
    const buildCut = async (b, b2, v, w, start, waveBriefs, built, restarts, recuts) => {
      const b3 = await recutDerive(b, b2)
      const r2 = await A(implPrompt(b3), { label: `${id} ${label}${b.id} recut implement`, phase: 'Build', model: modelOf(b3), agentType: 'foreman:implementer', schema: S.impl })
      const cs3 = await listWaveCommits(`${id} ${label}${b.id} recut wave ${w} commits`, w, start)
      const built3 = built.map((x) => (x.id === b.id ? b3 : x))
      let v3
      if (!good(cs3)) v3 = { ...v, r: { ...v.r, ok: false, problem: `re-cut: commits step failed${cs3 && cs3.problem ? ': ' + cs3.problem : ''}` } }
      else {
        const assigned3 = assignCommits(cs3.commits, built3)
        v3 = await judgeBrief(b3, r2, assigned3.byBrief[b.id] || [], w, start, waveBriefs, assigned3.loose[b.id])
      }
      v3.noReport = !!(v3.noReport || v.noReport)
      v3.hitCap = !!(v3.hitCap || v.hitCap)
      v3.restarts = restarts
      v3.recuts = recuts
      await saveBrief(v3, v3.regate ? { gatePassed: false, regatePending: true, implemented: true } : {})
      return v3
    }
    // a brief that failed after its restart gets one re-cut by the planner, built by a new implementer; returns the new verdict and the planner's reason, or no verdict with the reason when no cut was made
    // plannerLine adds a planning agent's line to the run log
    const plannerLine = (what, rc, b, agentLabel) => logLine({ kind: 'planner', task: id, round, what, model: AGENT_MODELS['foreman:planner'], briefs: good(rc) && rc.brief ? [b.id] : [], decisions: (rc && rc.decisions) || [], contradicts: (rc && rc.contradicts) || [], hitCap: hitCap(rc), ended: good(rc) ? 'ok' : (rc && rc.problem) || 'planner failed', cost: { model: AGENT_MODELS['foreman:planner'], agents: 1 } }, [agentLabel])
    const recutAndBuild = async (b, v, w, start, waveBriefs, built) => {
      const rc = await A(recutPrompt(b, v, start.head), { label: `${id} ${label}${b.id} recut`, phase: 'Build', agentType: 'foreman:planner', schema: S.recut })
      plannerLine(`recut ${b.id}`, rc, b, `${id} ${label}${b.id} recut`)
      await flushLog()
      if (!good(rc)) return { why: `the planner failed${rc && rc.problem ? ': ' + rc.problem : ''}` }
      if (!rc.cut) return { why: rc.reason || 'the planner made no cut' }
      const ck = checkCut(b, rc.brief, rc.reason)
      if (!ck.b2) return { why: ck.why }
      await record(`${folder}/briefs/${b.id}/recut`, { id: b.id, wave: b.wave, title: b.title }, { ok: true, problem: '', ...rc }, 'Build')
      log(`${id}: brief ${b.id} re-cut by the planner: ${rc.reason}`)
      // counted before the build, so a stop during it gives no second re-cut on a re-run
      await saveBrief({ ...v, restarts: 1, recuts: 1 })
      return { v: await buildCut(b, ck.b2, v, w, start, waveBriefs, built, 1, 1), why: rc.reason }
    }
    // a second 'contract wrong' report, or one the planner can't re-cut, stops the task; why says which
    const blockContractBroken = async (b, v, why) => {
      const report = contractWrongOf(v.r) || (v.r && v.r.problem) || ''
      const blocked = makeBlock(id, why ? `${id}: contract broken: brief ${b.id} reported 'contract wrong' (${report}); ${why}` : `${id}: contract broken: a second 'contract wrong' report, from brief ${b.id}: ${report}`, '', [], 'blocked', 'contract broken')
      await recordBlock(`${TF}/block`, blocked)
      log(`${id}: blocked: ${blocked.reason}`)
      return { blocked }
    }
    // a brief whose implementer reported 'contract wrong' goes to the planner, not to its restart; again is true for a saved report that was counted but not yet answered. Returns the new verdict, the task's block, or the change contract's send-back.
    const misfitRecut = async (b, v, w, start, waveBriefs, built, again) => {
      if (!again) {
        if (cwCount >= 1) return { blocked: await blockContractBroken(b, v) }
        cwCount = 1
        await saveCw()
      }
      const rc = await A(misfitPrompt(b, v, start.head), { label: `${id} ${label}${b.id} misfit recut`, phase: 'Build', agentType: 'foreman:planner', schema: S.misfit })
      plannerLine(`misfit recut ${b.id}`, rc, b, `${id} ${label}${b.id} misfit recut`)
      await flushLog()
      let why = ''
      let b2
      let revise = false
      if (!good(rc)) why = `the planner failed${rc && rc.problem ? ': ' + rc.problem : ''}`
      else if (rc.action === 'revise') { revise = true; why = rc.reason || 'no reason given' }
      else if (rc.action !== 'recut' || !rc.brief) why = rc.reason || 'the planner made no cut'
      else {
        const ck = checkCut(b, rc.brief, rc.reason)
        if (ck.b2) b2 = ck.b2
        else why = ck.why
      }
      if (!b2 && sendsBack(rc, contractID, cwActions)) {
        // no brief can fit a first report and the task has a change contract: it goes back to its drafter with the report, once per task
        const report = contractWrongOf(v.r) || (v.r && v.r.problem) || ''
        cwActions = [...cwActions, 'revise']
        revision = { plan: contractID, round, id: b.id, report, why, state: REVISION_STATE.sent, saved: { briefs: [], passed: [], implemented: [], failed: [] } }
        await saveCw()
        await saveBrief({ ...v, r: { ...v.r, ok: false, problem: `contract wrong: the change contract is sent back to its drafter: ${why}` } })
        log(`${id}: brief ${b.id} contract wrong: the change contract is sent back to its drafter`)
        logLine({ kind: 'contract-sent-back', task: id, round, id: b.id, plan: contractID, report, why })
        await flushLog()
        return { sendBack: { plan: contractID, round, id: b.id, report, why } }
      }
      if (!b2) {
        // no brief can fit and the change contract isn't sent back: the task blocks as contract broken, saying which the planner chose
        cwActions = [...cwActions, revise ? 'revise' : 'declined']
        await saveCw()
        const what = revise ? 'the planner says the change contract needs revising' : 'the planner could not re-cut it'
        await saveBrief({ ...v, r: { ...v.r, ok: false, problem: `contract wrong: ${what}: ${why}` } })
        log(`${id}: brief ${b.id} contract wrong: ${what}`)
        return { blocked: await blockContractBroken(b, v, `${what}: ${why}`) }
      }
      await record(`${folder}/briefs/${b.id}/misfit-recut`, { id: b.id, wave: b.wave, title: b.title }, { ok: true, problem: '', ...rc }, 'Build')
      log(`${id}: brief ${b.id} contract wrong: the planner re-cut the brief`)
      cwActions = [...cwActions, 'recut']
      await saveCw()
      const v3 = await buildCut(b, b2, v, w, start, waveBriefs, built, v.restarts, v.recuts || 0)
      if (!good(v3.r) && v3.contractWrong) return { blocked: await blockContractBroken(b, v3) }
      return { v: v3 }
    }
    for (const x of results) {
      if (x.skipped) { verdicts.push(x); continue }
      const { b, r0 } = x
      const mine = assigned.byBrief[b.id] || []
      let v
      const savedDrift = () => verdictDrift(b, mine, assigned.loose[b.id], waveBriefs, null)
      if (x.exhausted) {
        v = { b, r: { ...(x.exhausted.result || {}), ok: false, problem: x.exhausted.problem }, mine, regate: false, gate: { steps: x.exhausted.gate || [] }, gateCommit: '', drift: savedDrift(), restarts: 1, recuts: x.exhausted.recuts || 0, waveStart: start.head, contractWrong: false }
      }
      else if (x.cwSaved) v = { b, r: { ...(x.cwSaved.result || {}), ok: false, problem: x.cwSaved.problem }, mine, regate: false, gate: { steps: x.cwSaved.gate || [] }, gateCommit: '', drift: savedDrift(), restarts: x.cwSaved.restarts, recuts: x.cwSaved.recuts || 0, waveStart: start.head, contractWrong: true }
      else if (x.saved) v = { b, r: { ...(x.saved.result || {}), ok: false, problem: x.saved.problem }, mine, regate: false, gate: { steps: x.saved.gate || [] }, gateCommit: '', drift: savedDrift(), restarts: 0, waveStart: start.head, contractWrong: false }
      else {
        v = await judgeBrief(b, r0, mine, w, start, waveBriefs, assigned.loose[b.id])
        // a brief owed a regate is not recorded as passed: a re-run reads it as implemented and gates it again
        await saveBrief(v, v.regate ? { gatePassed: false, regatePending: true, implemented: true } : {})
      }
      // once the change contract is sent back, the wave's other briefs are saved as they stand, and one that didn't pass counts as not built for the re-plan; a pick among them still blocks the task at the wave's end
      if (sendBack) {
        wavesOut.briefs.push({ id: b.id, result: v.r })
        verdicts.push(v)
        continue
      }
      if (x.exhausted && v.recuts >= 1) {
        log(`${id}: brief ${b.id} failed after its re-cut; not re-cut again`)
        return blockUnbuildable(b, v, 'its one re-cut also failed')
      }
      // a brief whose implementer reported 'contract wrong' goes to the planner without using its restart
      const misfit = async (again) => {
        const m = await misfitRecut(v.b, v, w, start, waveBriefs, built, again)
        if (m.blocked || m.sendBack) return m
        v = m.v
      }
      if (!good(v.r) && v.contractWrong) {
        const m = await misfit(!!x.cwSaved)
        if (m && m.blocked) return m.blocked
        if (m && m.sendBack) { sendBack = m.sendBack; continue }
      }
      // a brief that failed, other than by a wrong change contract, gets one restart: a new implementer in a fresh context, given the failure, the gate's output and the old diff
      if (!good(v.r) && !v.contractWrong && v.restarts === 0) {
        log(`${id}: brief ${b.id} restart: ${v.r.problem}`)
        // counted before the restart runs, so a stop during it gives no second restart on a re-run
        await saveBrief({ ...v, restarts: 1 })
        const r1 = await A(restartPrompt(v.b, v, start.head),
          { label: `${id} ${label}${b.id} restart`, phase: 'Build', model: modelOf(b), agentType: 'foreman:implementer', schema: S.impl })
        const cs2 = await listWaveCommits(`${id} ${label}${b.id} restart wave ${w} commits`, w, start)
        let v2
        if (!good(cs2)) v2 = { ...v, r: { ...v.r, ok: false, problem: `restart: commits step failed${cs2 && cs2.problem ? ': ' + cs2.problem : ''}` }, restarts: 1 }
        else {
          const again = assignCommits(cs2.commits, built)
          const mine2 = again.byBrief[b.id] || []
          v2 = await judgeBrief(v.b, r1, mine2, w, start, waveBriefs, again.loose[b.id])
          v2.restarts = 1
        }
        v2.noReport = !!(v2.noReport || v.noReport)
        v2.hitCap = !!(v2.hitCap || v.hitCap)
        v = v2
        await saveBrief(v, v.regate ? { gatePassed: false, regatePending: true, implemented: true } : {})
      }
      // the restart's own report may say 'contract wrong'
      if (!good(v.r) && v.contractWrong) {
        const m = await misfit(false)
        if (m && m.blocked) return m.blocked
        if (m && m.sendBack) { sendBack = m.sendBack; continue }
      }
      // a brief that failed after its restart goes to the planner once; when no cut passes, the task blocks as unbuildable
      if (!good(v.r) && !v.contractWrong && v.restarts >= 1) {
        const rc = await recutAndBuild(v.b, v, w, start, waveBriefs, built)
        if (!rc.v) return blockUnbuildable(v.b, v, rc.why)
        v = rc.v
        // the re-cut brief may itself report 'contract wrong': that goes to the planner like a first report
        if (!good(v.r) && v.contractWrong) {
          const m = await misfit(false)
          if (m && m.blocked) return m.blocked
          if (m && m.sendBack) { sendBack = m.sendBack; continue }
        }
        if (!good(v.r)) return blockUnbuildable(v.b, v, `the planner's re-cut (${rc.why}) also failed`)
      }
      wavesOut.briefs.push({ id: b.id, result: v.r })
      verdicts.push(v)
    }
    // a send-back ends the waves once the wave's other results are saved: no regate or suite runs on this wave
    if (sendBack) {
      // a brief still owed its regate is saved as not built, since it will get none
      for (const x of verdicts) {
        if (x.skipped || !good(x.r) || !x.regate) continue
        x.r = { ...x.r, ok: false, problem: 'not built: the change contract was sent back before its regate' }
        await saveBrief(x)
      }
      // a brief of the send-back wave that passed with a pick contradicting an accepted record stops the task before the revision, as it would with no send-back
      const pickedBack = verdicts.find((x) => !x.skipped && good(x.r) && (x.r.contradicts || []).length)
      if (pickedBack) return { pick: pickedBack.r.contradicts }
      // every brief of an earlier wave passed, or the waves would have ended there
      const earlier = briefs.filter((b) => b.wave < w).map((b) => b.id)
      return { sendBack, passed: [...new Set([...resume.passed, ...earlier, ...verdicts.filter((x) => !x.skipped && good(x.r) && !x.regate).map((x) => x.b.id)])] }
    }
    // a brief that had failures deferred is gated again on the wave's final commit, once every brief of the wave has written
    const regates = verdicts.filter((x) => !x.skipped && good(x.r) && x.regate)
    if (regates.length) {
      const final = await step(`${id} ${label}wave ${w} final`, 'Build', `${HEAD(folder)}\n\nRun git rev-parse HEAD in ${I.worktree} and return it as head. Change nothing.`, obj({ head: STR }, ['head']))
      for (const x of regates) {
        const rg = good(final) ? await runGate(x.b, w, final.head, start.head, x.mine, [], waveBriefs, 'regate') : { ok: false, problem: `wave final step failed${final && final.problem ? ': ' + final.problem : ''}`, steps: [] }
        if (rg.ok) {
          await saveBrief(x, { regate: rg.steps })
          continue
        }
        const problem = `regate on the wave's final commit: ${rg.problem}`
        x.r = { ...x.r, ok: false, problem }
        const entry = wavesOut.briefs.find((e) => e.id === x.b.id)
        if (entry) entry.result = x.r
        await saveBrief(x, { regate: rg.steps })
      }
    }
    const failed = verdicts.filter((x) => !good(x.r))
    const picked = verdicts.find((x) => good(x.r) && (x.r.contradicts || []).length)
    if (picked) { pick = picked.r.contradicts; break }
    if (failed.length) { wavesOut.ok = false; wavesOut.problem = failed.map((x) => `brief ${x.b.id} failed${x.r ? ': ' + x.r.problem : ''}`).join('; '); break }
    // the full fast test suite on the wave's final commit: between waves its failures are only logged; after the last wave it must pass
    const lastWave = w === waveNums[waveNums.length - 1]
    if (built.length || lastWave) {
      const su = await step(`${id} ${label}wave ${w} suite`, 'Build',
        `${HEAD(folder)}\n\nRun ${I.product}'s full fast test suite in ${I.worktree} at its HEAD, the wave's final commit, as its development guide names it. Run no slow test. Return passed and failures, one per failure it reports, each with files (the repository-relative paths it names) and text (one or two lines). Change nothing.`, S.suite)
      await record(`${folder}/wave-${w}-suite`, { wave: w }, su || { ok: false, problem: 'suite step failed' }, 'Build')
      if (good(su) && su.passed) log(`${id}: wave ${w}: full test suite passed`)
      else {
        const why = good(su) ? su.failures.map((f) => f.text).join('; ') : (su && su.problem) || 'suite step failed'
        log(`${id}: wave ${w}: full test suite failed: ${why}`)
        if (lastWave) {
          const blocked = makeBlock(id, `${id}: the full test suite fails after its last wave: ${why}`, '', [], 'blocked', 'full test suite fails')
          await recordBlock(`${TF}/block`, blocked)
          log(`${id}: blocked: ${blocked.reason}`)
          return { blocked }
        }
      }
    }
  }
  if (pick) return { pick }
  return { wavesOut }
  }

  // contract stage comes before plan
  if (skip('contract')) {
    stages.contract = true
    log(`${id}: contract saved; not run again`)
  } else {
    const c = await contract()
    if (c && c.blocked) { stages.contract = false; return { id, stages, blocked: c.blocked } }
    if (!c) { stages.contract = false; return { id, stages } }
    stages.contract = true
  }

  // measure: the product's slow measurement on the packages the change contract touches, before the plan
  let measured = null
  if (skip('measure')) {
    stages.measure = true
    measured = s.measure || { ran: false }
    log(`${id}: measure saved; not run again`)
  } else {
    const ms = await step(`${id} measure setup`, 'Build',
      `${H('measure')}\n\nDo these in order and change nothing.
1. contract: run mason show ${id}; the ID of the plan with status accepted among its links in by derived_from, or empty, and then return at once with folders [] and command ''.
2. folders: from that change contract (mason show <contract>), the repository-relative folder of each \`### <path>\` heading under its \`## Examples\`, plus, for each \`## Change table\` row whose package no such heading holds, the folder of the file declaring that symbol in ${I.worktree}, found with the toolset's lookup tool or grep; each once.
3. command: run mason toolset ${I.product} <one file in each of those folders> and return the command of the tool whose role is measure, or '' when there is none or the toolset is null.
Return contract, folders, command.`, S.measure)
    const why = !good(ms) ? 'the measure setup step failed' : !ms.contract ? 'the task has no accepted change contract' : !ms.command ? 'the product lists no slow measurement for these packages' : !ms.folders.length ? 'the change contract names no package folder' : ''
    if (why) {
      measured = { ok: true, problem: '', ran: false, reason: why }
      await done('measure', { task: id }, measured)
    } else {
      const cmd = ms.folders.map((f) => ms.command.split('./...').join('./' + f)).join('; ')
      const results = `${TF}/measure/results.txt`
      const run = await step(`${id} measure run`, 'Build',
        `${H('measure')}\n\nRun the slow measurement. Make the folder ${TF}/measure first. Then, in ${I.worktree}, run this command in the background, writing its stdout and stderr to ${results}, and wait for it to exit (a foreground shell call is cut off well before the limit):
mason time-limit ${SLOW_LIMIT} ${shq(cmd)}
Return summary (a short result) and stopped (true when its error says it stopped at the time limit). Change nothing else.`, S.measureRun)
      measured = { ok: true, problem: '', ran: true, command: cmd, results, summary: good(run) ? run.summary : '', stopped: good(run) ? !!run.stopped : false, failed: !good(run) }
      await done('measure', { task: id, folders: ms.folders, command: ms.command }, measured)
    }
  }

  // the text that says how a plan's briefs are returned and bounded, and what goes in notes and what in gaps
  const BRIEF_RULES = `Return the briefs in order, each with its id, wave, title, full text, model, test and bounds. A brief's test is its one fast test command: it runs no slow test. A brief's bounds are symbols (each with its name, written <package>.<Name> (the package's last path element, then the symbol's name, as the change contract writes it), and one operation: add, change body, change signature or remove), helperFiles (the files where it may add new unexported helpers), packages (the folders of any package it moves: each move's source folder and its destination folder, each its own entry) and files (the files it may change; for a symbol brief, the files holding its symbols). With a change contract, a brief is bounded by symbols whether or not a toolset covers its files: where none does, work its symbols out from the code; a brief whose files hold no symbols, such as an agent's instructions in markdown, gives files only. Don't list call sites or golden files in the bounds. Give what you want the run to know, such as coverage, waves and choices below the bar, as notes. Gaps hold only the findings or acceptance criteria you couldn't cut into a brief: a moved issue, a cached copy, or a change contract (or task) that looks wrong is a note unless it leaves one uncut.`

  // plan
  let taskStart = ''
  let trailer = ''
  let plan = null
  let planSaved = false
  let contractID = ''
  if (skip('plan')) {
    plan = { ok: true, problem: '', briefs: s.briefs }
    taskStart = s.taskStart
    trailer = s.trailer
    contractID = s.contract || ''
    T.contract = contractID
    planSaved = true
    stages.plan = true
    log(`${id}: plan saved; reused, not planned again`)
    const tc = await cleanWorktree(`${id} take up clean`, TF)
    if (!good(tc)) return { id, stages }
    T.spans = takenUp(s.taskStart, s.spans || [], s.passHead, tc.head)
    await record(`${TF}/spans`, { task: id }, { ok: true, problem: '', spans: T.spans }, 'Build')
  } else {
  const fresh = await step(`${id} plan setup`, 'Build',
    `${H('plan')}\n\nDo these in order.
1. taskStart: run git rev-parse HEAD in ${I.worktree}.
2. trailer: the commit trailer lines ${I.product}'s development guide asks commits to end with, or the word none.
3. Fresh table: run git diff --name-only ${I.baseCommit}..HEAD in ${I.worktree}. Keep the files a toolset covers (mason toolset ${I.product} <files>). For each package folder holding such files, run this symbols command with ./<dir> in place of ./... and merge the outputs into ${TF}/plan/fresh-symbols.json (make the folder first): ${symbolsCommand || '(none: skip this step)'}
   If nothing changed, or the command is none, write no file.
4. contract: run mason show ${id}; the ID of the plan with status accepted among its links in by derived_from, or empty.
Return taskStart, trailer, contract.`, S.fresh)
  taskStart = good(fresh) ? fresh.taskStart : ''
  trailer = good(fresh) ? fresh.trailer : ''
  contractID = good(fresh) ? fresh.contract || '' : ''
  const freshPath = `${TF}/plan/fresh-symbols.json`
  const measureLine = measured && measured.ran
    ? `- slow measurement: ${measured.results} (${measured.command})${measured.stopped ? '; it was stopped at its time limit, so plan without it' : measured.failed ? '; it failed, so plan without it' : ''}`
    : '- slow measurement: none'
  let planPrompt = null
  if (good(fresh)) {
    planPrompt = `${H('plan')}\n\nPlan task ${id}.
- task: ${id}
- workspace: ${I.workspace}
- branch: ${I.branch}
- commit trailer: ${trailer}
- saved symbol table: ${WT}/symbols.json
- fresh symbol table: ${freshPath} (absent when no code changed)
${measureLine}
Run no slow test and no slow measurement yourself. ${BRIEF_RULES}`
    plan = await planBriefs({ head: H('plan'), prompt: planPrompt, label: `${id} plan`, contract: contractID, coverageLabel: `${id} coverage`, coverageFailed: `${id}: coverage step failed; the briefs' coverage could not be found, so they keep their symbols and their call sites are worked out from the code`, freshPath, check: (p) => wave0(p, contractID), round: 0, what: 'plan' })
  } else plan = { ok: false, problem: 'plan setup failed' }
  T.contract = contractID || T.contract
  if (!await done('plan', { task: id, branch: I.branch, trailer: good(fresh) ? trailer : null, savedTable: `${WT}/symbols.json`, freshTable: freshPath, setup: fresh, brief: planPrompt }, plan)) return { id, stages }
  T.spans = [{ from: taskStart, to: '' }]
  await record(`${TF}/spans`, { task: id }, { ok: true, problem: '', spans: T.spans }, 'Build')
  if ((plan.contradicts || []).length) return blockOnPick(plan.contradicts)
  }

  // a send-back: the change contract's revision, its re-plan and its waves, whose result stands as the waves or fix waves stage's
  const reviseAndBuild = async (planned, passed) => {
    if (revision.state === REVISION_STATE.sent || revision.state === REVISION_STATE.drafted) {
      const c = await contract(revision)
      if (c && c.blocked) return { blocked: c.blocked }
      if (!c) return { stopped: true }
      revision.state = REVISION_STATE.accepted
      await saveCw()
    }
    let rbriefs
    if (revision.state === REVISION_STATE.accepted) {
      const RP = `${TF}/revision/plan`
      const rFresh = `${RP}/fresh-symbols.json`
      const fr = await step(`${id} revision plan setup`, 'Build',
        `${HEAD(RP)}\n\nRun git diff --name-only ${I.baseCommit}..HEAD in ${I.worktree}. Keep the files a toolset covers (mason toolset ${I.product} <files>). For each package folder holding such files, run this symbols command with ./<dir> in place of ./... and merge the outputs into ${rFresh} (make the folder first): ${symbolsCommand || '(none: skip this step)'}\nIf nothing changed, or the command is none, write no file. Change nothing else.`)
      if (!good(fr)) { await record(RP, { task: id }, { ok: false, problem: 'revision plan setup failed' }, 'Build'); return { stopped: true } }
      const head = `${HEAD(RP)}\n- commit trailer: ${trailer}\n- saved symbol table: ${WT}/symbols.json\n- fresh symbol table: ${rFresh} (absent when no code changed)`
      const prompt = replanPrompt(head, id, revision.plan, planned, passed, revision.report, BRIEF_RULES)
      const rp = await planBriefs({
        head: HEAD(RP), prompt, label: `${id} revision plan`, contract: contractID, coverageLabel: `${id} revision coverage`, coverageFailed: `${id}: revision coverage step failed; the briefs' coverage could not be found, so they keep their symbols and their call sites are worked out from the code`, freshPath: rFresh, round: revision.round, what: 'revision plan',
        check: (p) => {
          const ids = p.briefs.map((b) => b.id)
          const zero = p.briefs.filter((b) => b.wave === 0).map((b) => b.id)
          const missing = planned.filter((b) => !passed.includes(b.id) && !ids.includes(b.id)).map((b) => b.id)
          const problem = !ids.length ? 'the revision plan has no briefs'
            : zero.length > 1 ? `the revision plan has ${zero.length} wave 0 briefs (${zero.join(', ')}); at most one is allowed`
              : missing.length ? `the revision plan leaves out briefs not yet built: ${missing.join(', ')}` : ''
          return problem ? { ...p, ok: false, problem } : p
        },
        finish: (p) => ({ ...p, briefs: p.briefs.map((b) => ({ ...b, inline: true })) }),
      })
      await record(RP, { task: id, brief: prompt }, rp || { ok: false, problem: 'revision plan failed' }, 'Build')
      if (!good(rp)) return { stopped: true }
      if ((rp.contradicts || []).length) return { pick: rp.contradicts }
      revision.state = REVISION_STATE.replanned
      await saveCw()
      rbriefs = rp.briefs
    } else rbriefs = revision.saved.briefs.map((b) => ({ ...b, inline: true }))
    const { passed: done, implemented, failed } = revision.saved
    return runWaves(rbriefs, `${TF}/revision/waves`, 'revision ', { passed: done, implemented, failed }, revision.round, true)
  }

  // waves
  const briefs = [...plan.briefs].sort((a, b) => a.wave - b.wave)
  if (skip('waves')) {
    stages.waves = true
    log(`${id}: waves saved; not run again`)
  } else {
    let wr = revision && revision.round === 0 ? { sendBack: revision, passed: s.passed } : await runWaves(plan.briefs, `${TF}/waves`, '', planSaved ? { passed: s.passed, implemented: s.implemented, failed: s.failed } : { passed: [], implemented: [], failed: [] }, 0, false)
    if (wr.blocked) return { id, stages, blocked: wr.blocked }
    if (wr.pick) return blockOnPick(wr.pick)
    if (wr.sendBack) {
      wr = await reviseAndBuild(plan.briefs, wr.passed)
      if (wr.blocked) return { id, stages, blocked: wr.blocked }
      if (wr.stopped) return { id, stages }
      if (wr.pick) return blockOnPick(wr.pick)
    }
    if (!await done('waves', { briefs: briefs.map((b) => ({ id: b.id, wave: b.wave, title: b.title, brief: b.brief })) }, wr.wavesOut)) return { id, stages }
  }

  // rounds: up to ROUNDS rounds of a slow step, a review and planned fix briefs; a task with nothing left to fix is finished
  if (skip('rounds')) {
    stages.rounds = true
    log(`${id}: rounds saved; not run again`)
    return { id, stages }
  }
  for (let n = 1; n <= ROUNDS; n++) {
    const RD = `${TF}/round-${n}`
    const RS = (s.rounds || []).find((r) => r.n === n) || { n, saved: [], slow: null, review: null, fixPlan: [], fixWaves: { passed: [], implemented: [], failed: [] } }
    const had = (name) => RS.saved.includes(name)
    const save = async (name, input, out) => {
      await record(`${RD}/${name}`, input, out || { ok: false, problem: `${name} agent failed` }, 'Build')
      if (!good(out)) log(`${id}: round ${n}: ${name} failed${out ? ': ' + out.problem : ''}`)
      return good(out)
    }

    // the slow step: the product's slow tests under mason time-limit, run once for the round
    let slow = null
    if (had('slow-tests')) {
      slow = RS.slow
      log(`${id}: round ${n}: slow tests saved; not run again`)
    } else {
      const sc = await step(`${id} slow command ${n}`, 'Build',
        `${HEAD(`${RD}/slow-tests`)}\n\nFind ${I.product}'s slow test command in its development guide, and return it as command: exactly as the guide writes it, or an empty string when the guide names none. Run nothing and change nothing.`, S.slowCommand)
      if (!good(sc)) slow = { ok: false, problem: 'the slow command step failed' }
      else if (!sc.command) slow = { ok: true, problem: '', summary: 'the development guide names no slow test command; none ran', passed: true, stopped: false }
      else slow = await step(`${id} slow tests ${n}`, 'Build',
        `${HEAD(`${RD}/slow-tests`)}\n\nRun ${I.product}'s slow tests in ${I.worktree}. Run this command in ${I.worktree}, in the background, and wait for it to exit (a foreground shell call is cut off well before the limit):\nmason time-limit ${SLOW_LIMIT} ${shq(sc.command)}\nReturn summary (a short result), passed (true when time-limit exited 0) and stopped (true when its error says it stopped at the time limit). Change nothing else.`, S.slow)
      if (!await save('slow-tests', { worktree: I.worktree, limit: SLOW_LIMIT }, slow)) return { id, stages }
    }

    // the review: findings to fix, and the low-severity ones left for the next build
    let rv = null
    if (had('review')) {
      rv = RS.review
      log(`${id}: round ${n}: review saved; not run again`)
    } else {
      const ls = await readLog()
      const drift = driftText(ls, id) + (ls.partial ? "\n- the run log couldn't be read back: the rows above are this pass's briefs only" : '')
      const rb = await step(`${id} review brief ${n}`, 'Build',
        `${HEAD(`${RD}/review`)}\n\nBuild the brief for a reviewer of task ${id}'s change, which is the commits task ${id} made on the run's branch, the ranges ${ownRanges(T.spans).join(' ')} in ${I.worktree} (read each with git log -p); it doesn't cover earlier tasks' commits. Read ${SKILL('review-change')}. Write the brief as its step 2 says, with:
- Intent: the task's Intent and Acceptance criteria from mason show ${id};
- What to read: the change in the ranges ${ownRanges(T.spans).join(' ')} in ${I.worktree} (each read with git log -p), and its development guide;
- the checklist, word for word from that step;
- the text of the foreman:testing-method skill (${SKILL('testing-method')}), pasted in word for word;
- the slow step's result for this round: ${slow.summary} (${slow.passed ? 'passed' : slow.stopped ? 'stopped at the time limit' : 'failed'});
- this definition: ${LOW_SEVERITY}; the reviewer returns it in deferred, not in findings.
Return the whole brief in brief.`, S.reviewBrief)
      const given = good(rb) ? reviewerPrompt(rb.brief, drift) : null
      let r
      if (!taskStart) r = { ok: false, problem: 'no task start to review from' }
      else if (given) r = await A(given, { label: `${id} review ${n}`, phase: 'Build', agentType: 'loremason:reviewer', schema: S.review })
      else r = { ok: false, problem: 'review brief failed' }
      // a reviewer that returned a verdict and findings reviewed the change, even when it set ok false: that is its verdict, not a failed stage, and its findings go to the fix rounds
      const reviewed = !!(r && !r.agentFailed && typeof r.verdict === 'string' && Array.isArray(r.findings))
      const found = reviewed ? (r.findings.length || r.ok ? r.findings : [r.problem || r.verdict]) : []
      const toFix = reviewed ? [...found, ...(slow.passed ? [] : [`slow tests ${slow.stopped ? 'stopped at the time limit' : 'failed'}: ${slow.summary}`])] : []
      rv = reviewed ? { ok: true, problem: '', verdict: r.verdict, findings: toFix, deferred: r.deferred || [] } : r
      if (!await save('review', { change: ownRanges(T.spans).join(' '), brief: given }, rv)) return { id, stages }
    }

    T.rounds.push({ n, verdict: rv.verdict, findings: rv.findings || [], deferred: rv.deferred || [] })
    if (rv.findings.length === 0) {
      await done('rounds', { rounds: n }, { ok: true, problem: '', rounds: n })
      return { id, stages }
    }
    if (n === ROUNDS) {
      const blocked = makeBlock(id, `${id}: findings still open after ${ROUNDS_TEXT} review and fix rounds`, rv.verdict, rv.findings, 'blocked', 'findings still open')
      await recordBlock(`${TF}/block`, blocked)
      log(`${id}: blocked: ${blocked.reason}`)
      return { id, stages, blocked }
    }

    // the fix plan: the findings cut into fix briefs by the planner's rules
    let fixBriefs = []
    if (had('fix-plan')) {
      fixBriefs = RS.fixPlan.map((b) => ({ ...b, inline: true }))
      log(`${id}: round ${n}: fix plan saved; reused, not planned again`)
    } else {
      const fixFresh = `${RD}/fix-plan/fresh-symbols.json`
      const fresh = await step(`${id} fix plan setup ${n}`, 'Build',
        `${HEAD(`${RD}/fix-plan`)}\n\nRun git diff --name-only ${I.baseCommit}..HEAD in ${I.worktree}. Keep the files a toolset covers (mason toolset ${I.product} <files>). For each package folder holding such files, run this symbols command with ./<dir> in place of ./... and merge the outputs into ${fixFresh} (make the folder first): ${symbolsCommand || '(none: skip this step)'}
If nothing changed, or the command is none, write no file. Change nothing else.`)
      let fp
      let prompt = null
      if (good(fresh)) {
        prompt = `${HEAD(`${RD}/fix-plan`)}\n\nCut the open review findings of task ${id}'s change into fix briefs, by the same rules and schema as a plan.
- task: ${id}
- workspace: ${I.workspace}
- branch: ${I.branch}
- commit trailer: ${trailer}
- saved symbol table: ${WT}/symbols.json
- fresh symbol table: ${fixFresh} (absent when no code changed)
- findings:
${rv.findings.map((f) => `  - ${f}`).join('\n')}
Run no slow test and no slow measurement yourself. Give the fix briefs ids F1, F2, ... in order and waves from 1; there is no wave 0. A fix brief's test is its one fast test command: it runs no slow test. ${BRIEF_RULES}`
        fp = await planBriefs({
          head: HEAD(`${RD}/fix-plan`), prompt, label: `${id} fix plan ${n}`, contract: contractID, coverageLabel: `${id} fix coverage ${n}`, coverageFailed: `${id}: round ${n}: fix coverage step failed; the fix briefs' coverage could not be found, so they keep their symbols and their call sites are worked out from the code`, freshPath: fixFresh, round: n, what: `fix plan ${n}`,
          check: (p) => {
            const zero = p.briefs.find((b) => b.wave === 0)
            if (zero) return { ...p, ok: false, problem: `fix brief ${zero.id}: wave 0; fix briefs start at wave 1` }
            if (p.briefs.length === 0 || (p.gaps || []).length) {
              return { ...p, ok: false, problem: `the fix plan can't cut ${p.briefs.length === 0 ? 'any brief' : 'every finding'} (${(p.gaps || []).join('; ') || 'no briefs returned'}); findings left open: ${rv.findings.join('; ')}` }
            }
            return p
          },
          finish: (p) => ({ ...p, briefs: p.briefs.map((b, k) => ({ ...b, id: `F${k + 1}`, inline: true })) }),
        })
      } else fp = { ok: false, problem: 'fix plan setup failed' }
      if (!await save('fix-plan', { findings: rv.findings, brief: prompt }, fp)) return { id, stages }
      if ((fp.contradicts || []).length) return blockOnPick(fp.contradicts)
      fixBriefs = fp.briefs
    }

    // the fix waves: the fix briefs through the gate, as the build's waves
    if (had('fix-waves')) {
      log(`${id}: round ${n}: fix waves saved; not run again`)
    } else {
      let wr = revision && revision.round === n ? { sendBack: revision, passed: RS.fixWaves.passed } : await runWaves(fixBriefs, `${RD}/fix-waves`, `fix ${n} `, RS.fixWaves, n, false)
      if (wr.blocked) return { id, stages, blocked: wr.blocked }
      if (wr.pick) return blockOnPick(wr.pick)
      if (wr.sendBack) {
        wr = await reviseAndBuild(fixBriefs, wr.passed)
        if (wr.blocked) return { id, stages, blocked: wr.blocked }
        if (wr.stopped) return { id, stages }
        if (wr.pick) return blockOnPick(wr.pick)
      }
      if (!await save('fix-waves', { briefs: fixBriefs.map((b) => ({ id: b.id, wave: b.wave, title: b.title })) }, wr.wavesOut)) return { id, stages }
    }
  }
  return { id, stages }
}

const saved = await resumeState()
if (!good(saved)) {
  log('resume: could not read the run folder; stopping so nothing is redone')
  const endOfRun = await saveEndOfRun([])
  return { runID: I.runID, finished: false, problem: 'could not read the run folder', endOfRun }
}
if (saved.writeTasks.saved) {
  accepted.push(...saved.writeTasks.tasks)
  dependsOn = saved.writeTasks.dependsOn || {}
  writeBlocked = saved.writeTasks.blocked || []
  symbolsCommand = saved.writeTasks.symbolsCommand || ''
  writeTasksOK = true
  log('write-tasks: output saved; not run again')
} else if (saved.writeTasks.tasksSaved) {
  accepted.push(...saved.writeTasks.tasks)
  dependsOn = saved.writeTasks.dependsOn || {}
  writeBlocked = saved.writeTasks.blocked || []
  log('write-tasks: tasks saved; saving the symbol table again')
  if (!saved.writeTasks.logged) await logWriteTasks({ blocked: writeBlocked }, AGENT_CALLS, '', saved.writeTasks.decisions || [])
  await saveSymbols({ tasks: accepted })
} else await writeTasks()
if (!writeTasksOK) {
  log('write-tasks: not saved; building nothing')
  const endOfRun = await saveEndOfRun([], accepted)
  return { runID: I.runID, finished: false, problem: 'write-tasks not saved', endOfRun }
}
if (!await closeOpenSpans(saved.tasks, accepted, saved.head || '')) {
  log("resume: could not save the spans a stopped pass left open; stopping so no review reads another task's commits")
  const endOfRun = await saveEndOfRun([], accepted)
  return { runID: I.runID, finished: false, problem: 'could not save open spans', endOfRun }
}
// taskLine adds a task's line to the run log: its review rounds, what was left open, whether it blocked and why, and the agent calls it used
async function taskLine(id, T, blocked, stopped, calls0) {
  const last = T.rounds.length ? T.rounds[T.rounds.length - 1] : null
  const open = blocked && blocked.openFindings && blocked.openFindings.length ? blocked.openFindings : last ? last.findings : []
  logLine({ kind: 'task', task: id, rounds: T.rounds, openFindings: [...open, ...T.rounds.flatMap((r) => r.deferred)], blocked: !!blocked, reason: blocked ? blocked.reason : '', class: blocked ? blocked.class : '', contract: T.contract, decisions: T.decisions, contradicts: T.contradicts,
    ended: blocked ? `blocked: ${blocked.reason}` : stopped ? `stopped: ${stopped}` : 'finished', cost: { model: 'mixed', agents: AGENT_CALLS - calls0 } })
  await flushLog()
}
const results = []
const blockedBy = {}
const blocks = []
for (const b of writeBlocked) { blockedBy[b.task] = b.reason; blocks.push(b) }
const held = new Set()
for (let i = 0; i < accepted.length; i++) {
  const id = accepted[i]
  const blocked = holdBack(id, dependsOn[id] || [], blockedBy, held)
  if (blocked) {
    await recordBlock(`${I.runFolder}/tasks/${String(i + 1).padStart(2, '0')}-${id}/block`, blocked)
    log(`${id}: blocked: ${blocked.reason}`)
    if (blocked.class === 'depends on blocked task') blockedBy[id] = blocked.reason
    else held.add(id)
    blocks.push(blocked)
    results.push({ id, stages: {}, blocked })
    await taskLine(id, newTaskLog(), blocked, '', AGENT_CALLS)
    continue
  }
  const s = saved.tasks.find((t) => t.id === id) || { id, saved: [], taskStart: '', trailer: '', briefs: [], passed: [], rounds: [] }
  // a block an earlier session saved stands until a person deletes its block file
  if (s.block) {
    const blocked = makeBlock(id, s.block.reason, s.block.lastVerdict || '', s.block.openFindings || [], 'blocked', s.block.class)
    log(`${id}: blocked, as saved: ${blocked.reason}`)
    blockedBy[id] = blocked.reason
    blocks.push(blocked)
    results.push({ id, stages: {}, blocked })
    continue
  }
  const calls0 = AGENT_CALLS
  const r = await buildTask(id, i + 1, { ...s, passHead: saved.head || '' })
  results.push(r)
  if (!r.skipped) await taskLine(id, r.log, r.blocked, r.stages && r.stages.rounds === true ? '' : STAGES.find((st) => !(r.stages && r.stages[st])) || 'unknown', calls0)
  if (r.blocked) { blockedBy[id] = r.blocked.reason; blocks.push(r.blocked); continue }
  if (!(r.stages && r.stages.rounds === true)) {
    held.add(id)
    if (!await afterStop(id, i + 1, r.log.spans)) break
  }
}
const finished = writeTasksOK && results.length === accepted.length && results.every((r) => r.blocked || (r.stages && r.stages.rounds === true))
if (finished) {
  await step('save finished', 'Build',
    `${HEAD(I.runFolder)}\n\n${exactly(`printf '%s' ${shq(JSON.stringify({ finished: true, tasks: accepted, blocked: blocks }))} | jq . > ${shq(I.runFolder + '/finished.json')}`)}`)
}
const endOfRun = await saveEndOfRun(blocks, [...accepted, ...saved.tasks.map((t) => t.contract).filter(Boolean)], finished)
return { runID: I.runID, finished, tasks: results, blocked: blocks, turnCaps: TURN_CAPS, endOfRun }
