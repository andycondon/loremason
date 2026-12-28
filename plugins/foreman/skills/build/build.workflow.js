export const meta = {
  name: 'foreman-build',
  description: 'Build a product from an accepted PRD: write its tasks, then plan, review, build, check and review each in turn, planning the next while one is built; then correct the docs those changes made wrong',
  phases: [
    { title: 'Write tasks', detail: 'one agent writes and accepts every task and saves them' },
    { title: 'Build', detail: 'per task: plan and its review, briefs in waves, the full suite, code review and one round of fixes, none when every finding is wording or taste; the next task is planned while one is built' },
    { title: 'Docs', detail: 'one agent reads all the docs against the run\'s changes; what they made wrong is corrected, read again and committed' },
  ],
}

// This script starts agents and passes names between them. It keeps no state
// and writes no file: `mason run` keeps the run's state in the run folder, and
// the agents read plans, briefs and failures from there.

const { run: RUN, pluginRoot: PLUGIN } = args
const FOLDER = RUN.runFolder
const ACTOR = `run:${RUN.id}`
// The product's full test suite. A run whose tasks aren't written yet has none:
// writing them finds it.
let suite = RUN.suite
const folderOf = (task) => `${FOLDER}/tasks/${task}`
const skillFile = (name) => `${PLUGIN}/skills/${name}/SKILL.md`

const HEAD = `This is build run ${RUN.id} of PRD ${RUN.prd}. It asks the person nothing.
- workspace: ${RUN.workspace}; run mason with LOREMASON_WORKSPACE=${RUN.workspace}
- product: ${RUN.product}, its folder ${RUN.productFolder}
- worktree: ${RUN.worktree}, a checkout of the product's repository on branch ${RUN.branch}: read, build and commit there, never in the product folder. Where the product folder is below its repository's root, the product is at the same place below the worktree's root.
- run folder: ${FOLDER}
- no mutation testing by hand: never change or remove code to see whether a test notices, in the worktree or in a copy. Judge by reading whether a test would fail without the change. One small test to confirm a fault you suspect is fine.
- time limit: give each command you choose yourself at most 2 minutes. One that reaches the limit is stopped, not retried. Run only the tests of the packages concerned. The commands this prompt or your brief gives you, and one run of the full test suite, are not bound by it.`

// ---- shapes the agents return ----

const STR = { type: 'string' }
const BOOL = { type: 'boolean' }
const list = (items) => ({ type: 'array', items })
const shape = (props) => ({ type: 'object', properties: props, required: Object.keys(props) })
const answer = (props, optional) => ({ type: 'object', properties: { ok: BOOL, problem: STR, ...props, ...(optional || {}) }, required: ['ok', 'problem', ...Object.keys(props)] })

const STOP = { stop: shape({ reason: STR, detail: STR }) }
const BRIEFS = list(shape({ id: STR, wave: { type: 'number' }, title: STR, model: STR }))
const FINDING = { severity: { type: 'string', enum: ['high', 'medium', 'low'] }, text: STR, file: STR }
const FINDINGS = list(shape(FINDING))
// The code review also says what kind each finding is.
const CODE_FINDINGS = list(shape({ ...FINDING, kind: { type: 'string', enum: ['fault', 'test_gap', 'wording'] } }))
const SCHEMA = {
  written: answer({ next: STR, suite: STR }),
  planned: answer({}, STOP),
  review: answer({ findings: FINDINGS }),
  codeReview: answer({ findings: CODE_FINDINGS }),
  briefs: answer({ briefs: BRIEFS }, STOP),
  saved: answer({ status: STR, briefs: BRIEFS, refused: STR }),
  begun: answer({ status: STR, briefs: BRIEFS, ahead: STR, changed: list(STR) }),
  built: answer({ planMisfit: shape({ flag: BOOL, reason: STR }) }),
  repaired: answer({}),
  wave: answer({ remaining: list(STR) }),
  checked: answer({ suitePassed: BOOL, slow: { type: 'string', enum: ['none', 'passed', 'failed', 'stopped'] } }),
  moved: answer({ status: STR, next: STR, ahead: STR }),
  asked: answer({ next: STR, ahead: STR }),
  docsRead: answer({ seen: STR, reports: list(shape({ page: STR, text: STR })), notes: STR }),
  corrected: answer({ left: STR }),
  committed: answer({ suitePassed: BOOL }),
}

// ---- calling agents ----

// The reasons a planner may stop a task for. The script itself stops one for
// code_broken and step_failed_twice.
const PLANNER_STOPS = ['contradicts_accepted', 'past_scope', 'public_interface']

class Stop extends Error {
  constructor(reason, detail) {
    super(`${reason}: ${detail}`)
    this.reason = reason
    this.detail = detail
  }
}

const AGAIN = 'An earlier try at this gave no result and may have done part of it. Look at what is already there before you do anything a second time.'

// call starts an agent. One that gives no result (it returns nothing, throws,
// returns ok false without a reason to stop, or returns what `good` refuses)
// is started once more, and the second time the task stops, naming the step.
// A review with findings is a result whatever its ok says: some reviewers put
// false there because the work they read isn't.
async function call(step, label, prompt, opts, good) {
  let problem = ''
  for (let tries = 1; tries <= 2; tries++) {
    let r = null
    try {
      r = await agent(tries === 1 ? prompt : `${prompt}\n\n${AGAIN}`, { label, ...opts })
      problem = r ? r.problem || (r.ok ? 'its answer did not hold what was asked' : 'it was not ok') : 'it returned nothing'
    } catch (e) {
      problem = e.message
    }
    const reason = r && r.stop && r.stop.reason
    if (reason && PLANNER_STOPS.includes(reason)) throw new Stop(reason, r.stop.detail)
    const found = r && r.findings && r.findings.length > 0
    if (r && (r.ok || found) && !reason && (!good || good(r))) return r
    if (reason) problem = `"${reason}" is not a reason a planner may stop for`
    log(`${label}: no result from ${step}: ${problem}`)
  }
  throw new Stop('step_failed_twice', `${step} failed twice: ${problem}`)
}

// quote a string for sh
const sh = (x) => "'" + String(x).split("'").join("'\\''") + "'"
const mason = (step, task, rest) => `mason run ${step} --run ${sh(FOLDER)}${task ? ` --task ${task}` : ''}${rest || ''}`
const feed = (value) => (value === undefined ? ' < /dev/null' : ` <<'JSON'\n${JSON.stringify(value)}\nJSON`)

// run is a step that only runs commands, in an agent that has only Bash, on a
// cheap model at low effort. A long command prints ENDED after it, so waiting
// for one that outlasts its shell call ends when it does, and not after a
// guessed time.
const ENDED = 'the command ended:'
const LONG = `Run it with one foreground Bash call, with the longest timeout Bash allows (600000 ms). Most of these commands end in seconds, so never sleep for a fixed time. Only when Bash says it moved the command to the background, wait with this, putting the output file Bash names in place of FILE, with the same timeout, and again for as long as it is cut off:
until grep -q '^${ENDED}' FILE; do sleep 2; done; cat FILE`
function run(step, task, command, ask, schema, good, opts) {
  const long = opts && opts.long
  return call(step, task ? `mason: ${task}` : 'mason',
    `Run this command exactly as written, and no other command${long ? ' but the wait below' : ''}. ${long ? LONG : 'Run it with Bash.'}\n\n${command}${long ? `\necho "${ENDED} $?"` : ''}\n\nThen return ${ask}`,
    { phase: (opts && opts.phase) || 'Build', agentType: 'foreman:command-runner', model: 'haiku', effort: 'low', schema }, good)
}

const planner = { phase: 'Build', agentType: 'foreman:run-planner' }
// What a reviewer's ok means, since it could be read as a verdict on the work.
const REVIEW_OK = 'ok is true when you could do the review, whatever you found; it is false only when you could not, and problem then says why.'
const reviewer = { phase: 'Build', agentType: 'loremason:reviewer', model: 'opus', schema: SCHEMA.review }
const implementer = { phase: 'Build', agentType: 'foreman:implementer' }

// ---- the steps of a run ----

async function writeTasks() {
  const r = await call('writing the tasks', 'write tasks', `${HEAD}

Write every task of the PRD, accept each as ${ACTOR}, and save them with:
${mason('save-tasks')}
Return next and suite: the \`next\` and \`suite\` that command prints.`,
    { phase: 'Write tasks', agentType: 'foreman:task-writer', schema: SCHEMA.written }, (w) => w.next)
  return r
}

// plan leaves a task with its plan reviewed and saved: it is then planned.
// `during` is the task being built meanwhile, when there is one.
async function plan(task, during) {
  const F = folderOf(task)
  const draft = `${F}/plan-draft.json`
  const meanwhile = during
    ? `\n\nTask ${during} is being built in the worktree now, so code there may be half changed or not build. Its plan, ${folderOf(during)}/plan.json, says what is coming. Change nothing in the worktree, by a command either.`
    : ''
  const about = `${HEAD}${meanwhile}\n\nTask: ${task}, its folder ${F}`
  await call('the plan', `plan: ${task}`, `${about}

Mode: draft. First run:
${mason('begin-task', task)}
Then design the task and write the plan to ${draft}.`, { ...planner, schema: SCHEMA.planned })

  const review = await call('the plan\'s review', `review plan: ${task}`, `${HEAD}${meanwhile}${during ? ' Code that is only half changed is not a fault of the plan: don\'t report it.' : ''}

Review the plan drafted for task ${task}, before anything is built from it. Change nothing.
- Intent: the task's Intent, Scope and Acceptance criteria (mason show ${task}).
- Work: the plan in ${draft}, against the code in the worktree.
- Report only these five faults, and nothing else:
  1. a scenario of the task that no brief builds or no test proves;
  2. two briefs of one wave that change the same file, or one that needs the other's code;
  3. a contradiction of an accepted decision or requirement;
  4. something that would lose the user's data;
  5. a rule that a domain package could hold, but that a brief builds in a command or that \`tests\` proves above the domain, whatever its \`whyNotDomain\` says. The testing method, ${skillFile('testing-method')}, says which layer proves what; a command's wiring and output are not rules. Judge the layer, not the wording: a weak reason for a test that does belong in the command is not a fault.
- The plan leaves the code to its builders on purpose. A choice it leaves open is not a fault, and neither is a corner case the task doesn't name. So 5 is only about where the plan does put a rule, never a place it leaves to the builder. Faults in how the code behaves are for the code review, which comes later.
Return findings, each with severity, text (the problem and its fix) and file; none when there are none. ${REVIEW_OK}`, reviewer)

  // fix starts the planner to correct the draft and save it.
  const save = `${mason('save-plan', task)} < ${sh(draft)}`
  const fix = (job) => call('fixing and saving the plan', `fix plan: ${task}`, `${about}

Mode: fix. ${job}
Return briefs: each saved brief's id, wave, title and model.`,
    { ...planner, schema: SCHEMA.briefs }, (r) => r.briefs.length > 0)

  if (review.findings.length) {
    return fix(`The plan in ${draft} was reviewed once. Apply the fixes, put what you leave unfixed in the plan's \`open\`, and save it with:
${save}
Findings:
${JSON.stringify(review.findings)}`)
  }

  // With nothing to fix, a command step saves the plan. A planned task with
  // briefs is saved whatever refused says: a second try is refused when the
  // first one saved.
  const planned = (r) => r.status === 'planned' && r.briefs.length > 0
  const refused = (r) => r.status === 'planning' && r.refused.trim() !== ''
  const saved = await run('save-plan', task, `${save}\n${mason('status')}`,
    `status: the \`status\` of ${task} in the last output; briefs: its \`remainingBriefs\`; refused: what save-plan printed when it refused, whole, and empty when it saved. ok is true whenever the last command printed the run, a refused save included.`,
    SCHEMA.saved, (r) => planned(r) || refused(r))
  if (planned(saved)) return
  return fix(`The review of the plan in ${draft} found nothing, but saving it was refused. Correct only what the save refused, and save the plan with:
${save}
The save refused:
${saved.refused}`)
}

// beginBuild moves a planned task to building and gives the briefs to build,
// with the task to plan meanwhile. Running it again on a task that is
// building changes nothing. A planned task stays planned when files its plan
// names have changed: the planner checks the plan first, with no second
// review, and the step is run again.
async function beginBuild(task) {
  const step = (good) => run('begin-build', task, `${mason('begin-build', task)}\n${mason('status')}`,
    `status: the \`status\` of ${task} in the last output; briefs: its \`remainingBriefs\`; changed: its \`changed\`, empty when it has none; ahead: the \`ahead\` of that output. An earlier command may refuse because it was already done; the last output decides.`,
    SCHEMA.begun, good)
  const building = (b) => b.status === 'building' && b.briefs.length > 0
  const begun = await step((b) => building(b) || (b.status === 'planned' && b.changed.length > 0))
  if (building(begun)) return begun
  await checkPlan(task)
  return step(building)
}

// checkPlan has the planner correct a saved plan whose files have changed, and
// save it again.
function checkPlan(task) {
  const F = folderOf(task)
  return call('checking the plan', `check plan: ${task}`, `${HEAD}

Task: ${task}, its folder ${F}
Mode: check. Files the saved plan names have changed since it was planned. The plan is ${F}/plan.json, and what changed is \`planCheck\` in ${F}/state.json. Check the plan against the code, and save it with:
${mason('save-plan', task)} < ${sh(`${F}/plan-draft.json`)}
Return briefs: each saved brief's id, wave, title and model.`,
    { ...planner, schema: SCHEMA.briefs }, (r) => r.briefs.length > 0)
}

// A brief's second try goes to a stronger model than its first.
const STRONGER = { haiku: 'sonnet', sonnet: 'opus' }

// build builds briefs wave by wave, each brief tried at most twice. `where`
// says where an agent reads a brief from.
async function build(task, briefs, where) {
  const F = folderOf(task)
  const state = `${F}/state.json`
  const tries = {}
  const misfit = {}
  let left = briefs
  while (left.length) {
    const wave = Math.min(...left.map((b) => b.wave))
    const now = left.filter((b) => b.wave === wave)
    const ended = await Promise.all(now.map((b) => {
      const second = tries[b.id]
        ? `\nThis is the brief's second try. Its commits are on the branch; read why it failed in ${state}, under \`briefs\`, its \`failure\`.${misfit[b.id] ? ' The last try flagged that the plan does not fit the code: read its reason there, under `planMisfit`.' : ''}`
        : ''
      tries[b.id] = (tries[b.id] || 0) + 1
      const first = b.model || 'sonnet'
      const model = second ? STRONGER[first] || first : first
      return call(`brief ${b.id}`, `build: ${task}/${b.id}`, `${HEAD}

This is a run brief. Task: ${task}. Brief: ${b.id} (${b.title}).
Read the brief in ${where(F, b.id)}. End each commit message with the line \`Brief: ${task}/${b.id}\`.${second}`,
        { ...implementer, model, schema: SCHEMA.built })
        .then((r) => ({ id: b.id, r }), (e) => ({ e }))
    }))
    // Every implementer has ended before anything else touches the worktree.
    const failed = ended.find((x) => x.e)
    if (failed) throw failed.e

    const said = ended.filter((x) => x.r.planMisfit.flag)
      .map((x) => ({ brief: x.id, planMisfit: x.r.planMisfit.reason || 'no reason given' }))
    for (const s of said) misfit[s.brief] = true
    // The wave and the try let the command be run again without counting twice.
    const which = ` --wave ${wave} --try ${Math.max(...now.map((b) => tries[b.id]))}`
    const checked = await run(`check-wave, wave ${wave}`, task, mason('check-wave', task, which) + feed(said.length ? said : undefined),
      'remaining: the id of each brief in `remainingBriefs`.', SCHEMA.wave, null, { long: true })
    left = left.filter((b) => checked.remaining.includes(b.id) && !(tries[b.id] >= 2))
  }
}

async function checkTask(task) {
  const out = `${folderOf(task)}/check.json`
  const r = await run('check-task', task, `${mason('check-task', task)} > ${sh(out)} && cat ${sh(out)}`,
    'suitePassed: `suite.passed`; slow: "none" when `slowTests.ran` is false, else "stopped" when `slowTests.stopped`, "passed" when `slowTests.passed`, and "failed" otherwise. ok is true whenever the command printed its result, a failed suite included.',
    SCHEMA.checked, null, { long: true })
  const why = r.slow === 'failed' ? 'failed' : r.slow === 'stopped' ? 'were stopped at their time limit' : ''
  return { passed: r.suitePassed, slow: why && { severity: 'high', text: `the slow tests ${why}: their output is in ${out}, under slowTests.output`, file: out } }
}

// checkAndRepair runs the full suite, with one repair when it fails.
async function checkAndRepair(task) {
  let checked = await checkTask(task)
  if (checked.passed) return checked
  const state = `${folderOf(task)}/state.json`
  await call('the repair', `repair: ${task}`, `${HEAD}

This is a repair in a run. Task: ${task}. The full test suite, \`${suite}\`, fails on the task's work: read \`suite.failure\` in ${state}. Make it pass without weakening a test; the plan is ${folderOf(task)}/plan.json. End each commit message with the line \`Brief: ${task}/repair\`.`,
    { ...implementer, schema: SCHEMA.repaired })
  checked = await checkTask(task)
  if (!checked.passed) throw new Stop('code_broken', `the full test suite still fails after one repair: see suite.failure in ${state}`)
  return checked
}

// finish finishes a task, saving its code review first when given one.
function finish(task, open, review) {
  const save = review ? `${mason('save-review', task)}${feed(review)}\n` : ''
  return run('finish-task', task,
    `${save}${mason('finish-task', task)}${feed(open.length ? open : undefined)}\n${mason('status')}`,
    `status: the \`status\` of ${task} in the last output; next and ahead: its \`next\` and \`ahead\`. An earlier command may refuse because it was already done; the last output decides.`,
    SCHEMA.moved, (r) => r.status === 'finished')
}

// reviewAndFix gives a built task its one code review and round of fixes. There
// is no round of fixes when every finding is wording or taste.
async function reviewAndFix(task, checked) {
  const F = folderOf(task)
  const review = await call('the code review', `review code: ${task}`, `${HEAD}

Review the code of task ${task}, once. Change nothing.
- Intent: the task's Intent and Acceptance criteria (mason show ${task}).
- Change: the commits \`git -C ${RUN.worktree} log --reverse -p --grep='^Brief: ${task}/' ${RUN.baseCommit}..HEAD\` shows.
- The approved plan: ${F}/plan.json. Compare the change with it.
- Mutation test: \`mutation\` in ${F}/state.json, when it is there. A tool made small changes to the task's lines, and \`uncaught\` is what it printed: the changes no fast test noticed. Report one only when it matters, because wrong behaviour could go in unnoticed; most don't. Its "Not covered" count takes in code that only slow tests reach. When \`stopped\` is true the list is partial, and with a \`failure\` there may be none: go on without it, and don't run the tool yourself.
- Checklist: the one under step 2 of ${skillFile('review-change')}; the testing method it names is ${skillFile('testing-method')}.
Return findings, each with severity, text (the problem and its fix), file and kind; none when there are none. ${REVIEW_OK}
The kind is \`fault\`, \`test_gap\` (a gap in the tests) or \`wording\` (wording or taste). Judge it by what the finding is about, never by its severity. A comment or message that says something untrue is a \`fault\`. \`wording\` is only a point about how something is put, or a preference.`,
    { ...reviewer, schema: SCHEMA.codeReview })

  // A failed or stopped slow test is never wording. With nothing but wording,
  // or nothing at all, every finding is left open and there are no fixes.
  if (!checked.slow && review.findings.every((f) => f.kind === 'wording')) {
    const open = review.findings.map((f) => ({ from: 'code_review', severity: f.severity, text: `${f.text} (${f.file})` }))
    return finish(task, [], { findings: open.length, fixes: [], open })
  }
  const findings = checked.slow ? [...review.findings, checked.slow] : review.findings

  const fixes = await call('the fix briefs', `plan fixes: ${task}`, `${HEAD}

Task: ${task}, its folder ${F}
Mode: fixes. The code review is over. Cut fix briefs for these findings, put what you won't fix in \`open\`, and save the review with:
${mason('save-review', task)}
Findings, ${findings.length}:
${JSON.stringify(findings)}
Return briefs: each fix brief's id, wave, title and model; none when nothing is to be fixed.`,
    { ...planner, schema: SCHEMA.briefs })
  // With nothing to fix, the check the review followed still stands. mason
  // lists a slow-test failure once, though the planner may have left it open.
  const slowOpen = (c) => (c.slow ? [{ from: 'slow_tests', severity: c.slow.severity, text: c.slow.text }] : [])
  if (!fixes.briefs.length) return finish(task, slowOpen(checked))
  await build(task, fixes.briefs, (folder, id) => `\`review.fixes\` of ${folder}/state.json, the entry with id ${id}`)

  const last = await checkAndRepair(task)
  return finish(task, slowOpen(last))
}

// buildTask takes a task from where it stands to finished. Once the task is
// being built it calls `building` with the task to plan meanwhile: the one
// begin-build gives, or else `ahead`, which came with the task's name.
async function buildTask(task, was, at, ahead, building) {
  const inPlan = (folder, id) => `\`briefs\` of ${folder}/plan.json, the entry with id ${id}`
  if (at.planning) {
    await plan(task)
    at.planning = false
  }
  if (['waiting', 'planning', 'planned'].includes(was.status)) {
    const begun = await beginBuild(task)
    building(begun.ahead)
    await build(task, begun.briefs, inPlan)
  } else {
    building(ahead)
    if (was.status === 'building') await build(task, was.remainingBriefs, inPlan)
  }
  return reviewAndFix(task, await checkAndRepair(task))
}

// stopTask stops a task. One stopped while planning may not have been begun.
// `current` is given for a task planned ahead: see stop.
function stopTask(task, why, planning, current) {
  const begin = planning ? `${mason('begin-task', task)}\n` : ''
  return run('stop-task', task,
    `${begin}${mason('stop-task', task, ` --reason ${why.reason} --detail ${sh(why.detail)}`)}${feed()}\n${mason('status')}`,
    `status: the \`status\` of ${task} in the last output; next and ahead: its \`next\` and \`ahead\`. An earlier command may refuse; the last output decides.`,
    SCHEMA.moved, (r) => r.status === 'stopped' || (r.status === 'waiting' && !!current && current.over))
}

// ---- the docs ----

const docs = { phase: 'Docs', agentType: 'foreman:doc-checker', model: 'sonnet', schema: SCHEMA.docsRead }
const DOCS_ROUNDS = 2

// recheckDocs has all the docs read against what the run changed, and what is
// wrong corrected, read again and committed. A problem here never fails the
// run, whose code is done: it is returned for the person, with every report
// that is left.
async function recheckDocs() {
  const out = { seen: '', corrected: [], left: [], notes: '', problem: '' }
  try {
    const REPORTS = 'reports: your numbered list, each with page (its path from the top of the worktree) and text (the sentence quoted, or what is missing, what is true and where that is shown); empty when you have none. ok is true when you could do the read, whatever you found.'
    const read = await call('the read of the docs', 'read docs', `${HEAD}

The run's code is written. Your job is the read against a change.
- The repo's folder: ${RUN.worktree}
- The change: ${RUN.baseCommit}..HEAD, all that this run changed. Take a commit whose task stopped as it is: the docs describe the code that is there.
- The pages: README.md, every .md file that git lists under docs/, and any other in an area of \`docs.areas\` in .loremason.yaml. Leave out pages that say how things were or were meant to be, such as design documents and records of decisions. Where the product is below the top of the worktree, take its own README.md and docs/ too. With no pages, return no reports. When they hold over 100,000 words, read none and return ok false, saying how many.
Return seen: what someone would now see differently, in one to three sentences; notes: doubts you couldn't settle, what you didn't read and other text gone stale, such as a command's help, empty when there is none; and ${REPORTS}`, docs)
    out.seen = read.seen
    out.notes = read.notes
    out.left = read.reports

    for (let round = 1; round <= DOCS_ROUNDS && out.left.length; round++) {
      const pages = [...new Set(out.left.map((r) => r.page))]
      const ended = await Promise.all(pages.map((page) => call('correcting a page', `correct ${page}`, `${HEAD}

Your job is to correct a page, not to write one.
- The repo's folder: ${RUN.worktree}
- The page: ${page}. Other pages may be being corrected now: leave them alone.
- The problems:
${out.left.filter((r) => r.page === page).map((r, i) => `${i + 1}. ${r.text}`).join('\n')}
Commit nothing. Return left: each problem you left as it was and why, empty when there is none.`,
        { phase: 'Docs', agentType: 'foreman:doc-writer', schema: SCHEMA.corrected }).then(() => null, (e) => e)))
      // Every writer has ended before anything else touches the worktree.
      out.corrected = [...new Set([...out.corrected, ...pages])]
      const failed = ended.find((e) => e)
      if (failed) throw failed

      const again = await call('the read of the corrected sentences', 'read corrections', `${HEAD}

Your job is the read of corrected sentences.
- The repo's folder: ${RUN.worktree}
- The sentences: those \`git -C ${RUN.worktree} diff HEAD\` shows as added or changed. Nothing is committed yet.
- These were reported before the correction. Report again each that still stands:
${JSON.stringify(out.left)}
Return seen and notes, both empty unless there is something the person must know; and ${REPORTS}`, docs)
      out.left = again.reports
      if (again.notes) out.notes = [out.notes, again.notes].filter(Boolean).join('\n')
    }
  } catch (e) {
    if (!(e instanceof Stop)) throw e
    out.problem = e.detail
  }
  if (!out.corrected.length) return out

  // The corrections are committed even when a report is left or a step failed:
  // the person gets both. Uncommitted, they would be lost to a run taken up
  // again. Anything else a docs agent changed is thrown away. Tests can read
  // docs, so the suite runs once more.
  try {
    const tested = await run('committing the docs', '', `cd ${sh(RUN.worktree)} || exit 1
git ls-files -z -mo --exclude-standard -- '*.md' '*.svg' '*.png' | git add --pathspec-from-file=- --pathspec-file-nul
git diff --cached --quiet || git commit -q -m 'Correct the docs that this run made wrong' -m ${sh(`Run: ${RUN.id}`)}
git reset -q --hard
cd "$(git -C ${sh(RUN.productFolder)} rev-parse --show-prefix | sed 's,^$,.,')" || exit 1
if (
${suite}
); then echo 'the suite passed'; else echo 'the suite failed'; fi`,
      'suitePassed: true when the output says "the suite passed", false when it says "the suite failed". ok is true whenever it says either, a failed suite included.',
      SCHEMA.committed, null, { long: true, phase: 'Docs' })
    if (!tested.suitePassed) out.problem = [out.problem, `the full test suite, \`${suite}\`, fails with the docs corrected: see the last commit on ${RUN.branch}`].filter(Boolean).join('; ')
  } catch (e) {
    if (!(e instanceof Stop)) throw e
    out.problem = [out.problem, e.detail].filter(Boolean).join('; ')
  }
  return out
}

// ---- the run ----

// What this pass knows: the tasks whose plan it saved, and those that have
// finished or stopped.
const saved = new Set()
const ended = new Set()

// stop stops a task that threw `why`. It gives the step's answer, or `halt`,
// the problem that ends the run, when the task can't be stopped. A task planned
// ahead, given with `current`, may never have begun: once the current task is
// over, an answer that it is still waiting is a result too, and it is left so.
async function stop(task, why, planning, current) {
  log(`${task} stops: ${why.message}`)
  try {
    const end = await stopTask(task, why, planning, current)
    if (end.status === 'stopped') ended.add(task)
    else log(`${task} never began: it is left waiting`)
    return end
  } catch (again) {
    if (!(again instanceof Stop)) throw again
    return { halt: `${task} could not be stopped (${again.detail}); it had stopped for ${why.message}` }
  }
}

// planAhead plans a task while `during` is built. One that stops is stopped,
// and the one then ahead is planned, but only while `during` is still the task
// being built: `current` isn't over (finished or begun to stop), and the stop's
// answer still names `during` next. Otherwise the `ahead` of that answer is
// behind the next task, which the main loop takes up. One that never began is
// left waiting. It gives `halt` when the run must end.
async function planAhead(first, during, current) {
  let task = first
  while (task && !saved.has(task) && !ended.has(task)) {
    try {
      await plan(task, during)
      saved.add(task)
      return
    } catch (e) {
      if (!(e instanceof Stop)) throw e
      const end = await stop(task, e, true, current)
      if (end.halt) return end
      const stillDuring = end.status === 'stopped' && end.next === during && !current.over
      task = stillDuring ? end.ahead : ''
    }
  }
}

// takeUp takes the task being built to its end, finished or stopped.
async function takeUp(task, was, at, ahead, current, building) {
  try {
    const end = await buildTask(task, was, at, ahead, building)
    current.over = true
    ended.add(task)
    return end
  } catch (e) {
    current.over = true
    if (!(e instanceof Stop)) throw e
    return stop(task, e, at.planning)
  }
}

const failed = (problem) => ({ ok: false, problem, runFolder: FOLDER })

let next = RUN.next
let ahead = RUN.ahead
let anyFinished = RUN.tasks.some((t) => t.status === 'finished')
if (!RUN.tasks.length) {
  try {
    const written = await writeTasks()
    next = written.next
    suite = written.suite
  } catch (e) {
    if (!(e instanceof Stop)) throw e
    return failed(e.detail)
  }
}

while (next) {
  const task = next
  if (ended.has(task)) return failed(`${task} was named next again after the run was done with it`)
  // A task this pass hasn't touched stands as it did when the run was started.
  const was = saved.has(task) ? { status: 'planned' } : RUN.tasks.find((t) => t.task === task) || { status: 'waiting' }
  const at = { planning: was.status === 'waiting' || was.status === 'planning' }
  // Each side gives its problem as a value, so that the other is let end before
  // the run does, and no promise is left without a handler.
  const current = { over: false }
  let beside
  const building = (other) => { beside = planAhead(other, task, current).catch((thrown) => ({ thrown })) }
  const mine = await takeUp(task, was, at, ahead, current, building).catch((thrown) => ({ thrown }))
  const theirs = await beside
  const bad = [mine, theirs].find((x) => x && ('thrown' in x || x.halt))
  if (bad) {
    if ('thrown' in bad) throw bad.thrown
    return failed(bad.halt)
  }
  if (mine.status === 'finished') anyFinished = true
  next = mine.next
  ahead = mine.ahead
  // The two sides' last answers may cross: one read before the other side's
  // task ended still names it.
  if (ended.has(next) || ended.has(ahead)) {
    try {
      const now = await run('status', task, mason('status'), 'next and ahead: its `next` and `ahead`. ok is true whenever the command printed the run.', SCHEMA.asked)
      next = now.next
      ahead = now.ahead
    } catch (e) {
      if (!(e instanceof Stop)) throw e
      return failed(e.detail)
    }
  }
}
return { ok: true, problem: '', runFolder: FOLDER, docs: anyFinished ? await recheckDocs() : null }
