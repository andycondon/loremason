var TESTS = [], FAILS = 0

function test(name, fn) { TESTS.push({ name: name, fn: fn }) }
function eq(what, got, want) {
  if (JSON.stringify(got) !== JSON.stringify(want)) { FAILS++; print('FAIL ' + CURRENT + ': ' + what + '\n  got  ' + JSON.stringify(got) + '\n  want ' + JSON.stringify(want)) }
}
function has(what, text, part) { if (String(text).indexOf(part) < 0) eq(what, text, 'text holding ' + JSON.stringify(part)) }
var CURRENT = ''

function labels(part) { return CALLS.map(function (c) { return c.label }).filter(function (l) { return !part || l.indexOf(part + ': ') === 0 }) }
function keys() { return CALLS.map(function (c) { return c.key }) }
function calls(key) { return CALLS.filter(function (c) { return c.key === key }) }
function prompt(key, n) { var c = calls(key)[n || 0]; return c ? c.prompt : '' }
function at(event) { var i = EVENTS.indexOf(event); if (i < 0) eq('happened', EVENTS, event); return i }

var TWO_WAVES = [{ id: 'B1', wave: 1, model: 'haiku' }, { id: 'B2', wave: 1 }, { id: 'B3', wave: 2 }, { id: 'B4', wave: 2 }]
var FINDING = { severity: 'high', text: 'it leaks', file: 'a', kind: 'fault' }
function fourBriefs() { return task('A', { briefs: TWO_WAVES, fixes: [{ id: 'F1', wave: 1 }], findings: [FINDING], planFindings: [{ severity: 'low', text: 'name the helper', file: 'plan' }] }) }

// ---- the criteria of the task that asks for this workflow ----

test('tasks are built in their saved order', async function () {
  setup([task('A'), task('B', { blockedBy: ['A'] })], { unwritten: true })
  var r = await runScript()
  eq('ok', r.ok, true)
  eq('written first', labels()[0], 'write tasks')
  has('the writer saves them', prompt('write tasks'), "mason run save-tasks --run '/runs/R'")
  has('the writer accepts as the run', prompt('write tasks'), 'accept each as run:R')
  has('the writer saves what blocks what', TASK_WRITER_MD, '--blocked-by <task>')
  eq('second built after the first finished', at('end finish-task A') < at('start build: B/B1'), true)
})

test('a plan is fixed before it is built, with no second review', async function () {
  setup([task('A', { planFindings: [{ severity: 'high', text: 'a caller is missing', file: 'x' }] })])
  await runScript()
  has('the fixer is given the finding', prompt('fix plan: A'), 'a caller is missing')
  has('and saves', prompt('fix plan: A'), "mason run save-plan --run '/runs/R' --task A < '/runs/R/tasks/A/plan-draft.json'")
  eq('one review', labels('review plan').length, 1)
  eq('built after the fixes', at('end fix plan: A') < at('start build: A/B1'), true)
})

test('a brief says all an implementer needs', async function () {
  setup([task('A')])
  await runScript()
  ;['"symbols"', '"callers"', '"readFirst"', '"reuse"'].forEach(function (f) { has('the plan asks for ' + f, RUN_PLANNER_MD, f) })
  has('read from the run folder', prompt('build: A/B1'), '`briefs` of /runs/R/tasks/A/plan.json, the entry with id B1')
})

test('a plan is reviewed for its boundaries only', async function () {
  setup([task('A')])
  await runScript()
  var asked = prompt('review plan: A')
  ;['a scenario of the task that no brief builds', 'two briefs of one wave', 'a contradiction of an accepted decision', "lose the user's data"].forEach(function (f) { has('asks for ' + f, asked, f) })
  has('nothing else', asked, 'Report only these four faults, and nothing else')
})

test('the second try of a brief goes to a stronger model', async function () {
  setup([task('A', { briefs: [{ id: 'B1', wave: 1, model: 'haiku' }, { id: 'B2', wave: 1, model: 'sonnet' }, { id: 'B3', wave: 1, model: 'opus' }], fails: { B1: 1, B2: 1, B3: 1 } })])
  await runScript()
  var models = function (b) { return calls('build: A/' + b).map(function (c) { return c.opts.model }) }
  eq('each try', [models('B1'), models('B2'), models('B3')], [['haiku', 'sonnet'], ['sonnet', 'opus'], ['opus', 'opus']])
})

test('every agent that thinks is given the two limits', async function () {
  setup([task('A', { suite: [false, true], findings: [FINDING], fixes: [{ id: 'F1', wave: 1 }] })], { unwritten: true })
  await runScript()
  CALLS.filter(function (c) { return c.label.indexOf('mason: ') !== 0 }).forEach(function (c) {
    has(c.label, c.prompt, 'no mutation testing by hand')
    has(c.label, c.prompt, 'at most 2 minutes')
  })
})

test('a brief fails once and is built again from the same brief', async function () {
  setup([task('A', { fails: { B1: 1 } })])
  await runScript()
  eq('tried twice', labels('build'), ['build: A/B1', 'build: A/B1'])
  has('told where the failure is', prompt('build: A/B1', 1), 'read why it failed in /runs/R/tasks/A/state.json')
  eq('first try is not', prompt('build: A/B1').indexOf('second try'), -1)
  eq('one planner run for the plan, one step to save it', [labels('plan').length, calls('save-plan A').length, labels('fix plan').length, labels('plan fixes').length], [1, 1, 0, 0])
  eq('finished', WORLD.tasks.A.status, 'finished')
})

test('a brief fails twice and the task goes on', async function () {
  setup([task('A', { briefs: TWO_WAVES, fails: { B1: 2 } })])
  await runScript()
  eq('tried twice, the others once', labels('build'), ['build: A/B1', 'build: A/B2', 'build: A/B1', 'build: A/B3', 'build: A/B4'])
  eq('not stopped', [WORLD.tasks.A.status, calls('stop-task A').length], ['finished', 0])
})

test('an implementer says the plan does not fit', async function () {
  setup([task('A', { fails: { B1: 1 }, misfit: { B1: { flag: true, reason: "Store has no Load; it's Read" } } })])
  await runScript()
  eq('the check is told', fed(prompt('check-wave A'), 'check-wave'), [{ brief: 'B1', planMisfit: "Store has no Load; it's Read" }])
  has('the retry is sent to the reason', prompt('build: A/B1', 1), 'read its reason there, under `planMisfit`')
  eq('no planner is started for it', [labels('plan').length, labels('fix plan').length, labels('plan fixes').length], [1, 0, 0])
})

test('a report that only sounds like a misfit', async function () {
  setup([task('A', { fails: { B1: 1 }, misfit: { B1: { flag: false, reason: 'the plan does not fit at all' } } })])
  await runScript()
  eq('no report', fed(prompt('check-wave A'), 'check-wave'), undefined)
  eq('not told', prompt('build: A/B1', 1).indexOf('planMisfit'), -1)
})

test('broken code gets one repair', async function () {
  setup([task('A', { suite: [false, true] })])
  await runScript()
  eq('order', keys().filter(function (k) { return /check-task|repair|review code/.test(k) }), ['check-task A', 'repair: A', 'check-task A', 'review code: A'])
  has('commit line', prompt('repair: A'), '`Brief: A/repair`')
  has('told where the failure is', prompt('repair: A'), '`suite.failure` in /runs/R/tasks/A/state.json')
  eq('finished', WORLD.tasks.A.status, 'finished')
})

test('broken code that cannot be repaired stops the task', async function () {
  setup([task('A', { suite: [false, false] }), task('B')])
  await runScript()
  eq('stopped', [WORLD.tasks.A.status, WORLD.tasks.A.reason], ['stopped', 'code_broken'])
  eq('one repair, no code review', [labels('repair').length, calls('review code: A').length], [1, 0])
  eq('the run goes on', WORLD.tasks.B.status, 'finished')
})

test('a task that contradicts something accepted stops and the rest are built', async function () {
  setup([task('A', { stop: { at: 'plan', reason: 'contradicts_accepted', detail: "it breaks dec_1, 'no cache'" } }), task('B', { blockedBy: ['A'] }), task('C')])
  var r = await runScript()
  eq('ok', r.ok, true)
  eq('reason', WORLD.tasks.A.reason, 'contradicts_accepted')
  has('the decision is named', WORLD.tasks.A.detail, 'dec_1')
  has('begun so it can be stopped', prompt('stop-task A'), 'mason run begin-task')
  has('nothing is left on standard input', prompt('stop-task A'), "' < /dev/null\nmason run status")
  eq('no retry of a stop', labels('plan').filter(function (l) { return l === 'plan: A' }).length, 1)
  eq('others', [WORLD.tasks.B.status, WORLD.tasks.C.status], ['waiting', 'finished'])
})

test('each reason a planner may stop for, from each of its calls', async function () {
  var cases = [['plan', 'past_scope'], ['fix plan', 'public_interface'], ['plan fixes', 'contradicts_accepted']]
  for (var i = 0; i < cases.length; i++) {
    setup([task('A', { findings: [FINDING], planFindings: [FINDING], stop: { at: cases[i][0], reason: cases[i][1], detail: 'x' } })])
    await runScript()
    eq(cases[i][0], [WORLD.tasks.A.reason, labels(cases[i][0]).length], [cases[i][1], 1])
  }
  eq('after the plan is saved, no begin', prompt('stop-task A').indexOf('begin-task'), -1)
})

test('one code review and one round of fixes', async function () {
  setup([task('A', { findings: [FINDING], fixes: [{ id: 'F1', wave: 1 }, { id: 'F2', wave: 2 }] })])
  await runScript()
  eq('one review', labels('review code').length, 1)
  has('the planner is given the finding', prompt('plan fixes: A'), 'it leaks')
  has('and saves the review', prompt('plan fixes: A'), "mason run save-review --run '/runs/R' --task A")
  eq('fixes then the suite then finish', keys().slice(keys().indexOf('plan fixes: A')), ['plan fixes: A', 'build: A/F1', 'check-wave A', 'build: A/F2', 'check-wave A', 'check-task A', 'finish-task A', 'read docs'])
  has('read from the review', prompt('build: A/F1'), '`review.fixes` of /runs/R/tasks/A/state.json, the entry with id F1')
  eq('finish alone', prompt('finish-task A').indexOf('save-review'), -1)
})

test('the code review sees the plan', async function () {
  setup([task('A')])
  await runScript()
  has('plan', prompt('review code: A'), '/runs/R/tasks/A/plan.json')
  has('commits', prompt('review code: A'), "--grep='^Brief: A/' c0..HEAD")
  has('uncaught mutants', prompt('review code: A'), '`mutation` in /runs/R/tasks/A/state.json')
  has('checklist by path', prompt('review code: A'), '/pl/skills/review-change/SKILL.md')
})

test('a step that gives no result twice stops the task, naming it', async function () {
  setup([task('A')])
  REPLIES['check-wave A'] = [null, null]
  await runScript()
  eq('twice', calls('check-wave A').length, 2)
  eq('stopped', WORLD.tasks.A.reason, 'step_failed_twice')
  has('named', WORLD.tasks.A.detail, 'check-wave, wave 1')
})

// ---- the criteria of the task that asks for a short build skill ----

test('the skill is short, in sections, and names only steps mason run has', async function () {
  eq('words', SKILL_MD.split(/\s+/).filter(String).length < 900, true)
  eq('headings', SKILL_MD.match(/^## .*$/gm), ['## Starting', '## Resuming', '## Running', '## Reporting'])
  var steps = ['start', 'log-pass', 'status', 'end']
  eq('steps', SKILL_MD.match(/mason run [a-z-]+/g).filter(function (s) { return steps.indexOf(s.slice(10)) < 0 }), [])
})

test('the skill starts the run from the branch a person names', async function () {
  var line = function (start) { return SKILL_MD.split('\n').filter(function (l) { return l.indexOf(start) === 0 })[0] || '' }
  has('the argument hint offers it', line('argument-hint:'), '[--from-branch <branch>]')
  has('the start step passes it', line('3. **Start the run.**'), 'adding `--from-branch <branch>` only when one was named')
  ;['`--from`', '`--to`', '`--task`', 'is not an option', 'and running it again resumes where it stopped', 'stop before running anything'].forEach(function (f) { has('still refused: ' + f, line('1. **Check the arguments.**'), f) })
})

test('the skill says where a new run started from before any agent starts', async function () {
  var line = function (start) { return SKILL_MD.split('\n').filter(function (l) { return l.indexOf(start) === 0 })[0] || '' }
  var start = line('3. **Start the run.**')
  ;['When `tasks` is empty, tell the person', '`baseBranch`', '`baseCommit`', 'give the commit alone, not the run\'s `branch`'].forEach(function (f) { has('the start step: ' + f, start, f) })
  eq('before the workflow starts', SKILL_MD.indexOf(start) < SKILL_MD.indexOf('**Start the workflow**'), true)
})

test('the skill gives the command\'s message and starts no agents when a run is refused', async function () {
  var start = SKILL_MD.split('\n').filter(function (l) { return l.indexOf('3. **Start the run.**') === 0 })[0] || ''
  ;['If it refuses', 'default branch', 'give its message as is and stop', 'never pick or switch a branch, or retry'].forEach(function (f) { has('the start step: ' + f, start, f) })
  eq('before the workflow starts', SKILL_MD.indexOf(start) < SKILL_MD.indexOf('**Start the workflow**'), true)
})

// ---- what a run starts ----

test('every agent a run of four briefs with findings starts', async function () {
  setup([fourBriefs()], { unwritten: true })
  await runScript()
  eq('by name', keys(), ['write tasks', 'plan: A', 'review plan: A', 'fix plan: A', 'begin-build A', 'build: A/B1', 'build: A/B2', 'check-wave A', 'build: A/B3', 'build: A/B4', 'check-wave A', 'check-task A', 'review code: A', 'plan fixes: A', 'build: A/F1', 'check-wave A', 'check-task A', 'finish-task A', 'read docs'])
  var parts = ['write tasks', 'read docs', 'plan', 'review plan', 'fix plan', 'build', 'repair', 'review code', 'plan fixes', 'mason']
  eq('labels', labels().filter(function (l) { return !/^(write tasks|read docs|[a-z ]+: [^\/]+(\/[^\/]+)?)$/.test(l) || parts.indexOf(l.split(': ')[0]) < 0 }), [])
  eq('a wave at once', MAXINFLIGHT, 2)
  var types = {}
  CALLS.forEach(function (c) { types[c.opts.agentType] = true })
  eq('nothing drafts a contract, reviews a task or measures', Object.keys(types).sort(), ['foreman:command-runner', 'foreman:doc-checker', 'foreman:implementer', 'foreman:run-planner', 'foreman:task-writer', 'loremason:reviewer'])
  eq('no contract, task review or measure asked for', CALLS.filter(function (c) { return /change.contract|task-review|measur/i.test(c.prompt) }).map(function (c) { return c.label }), [])
  eq('steps are cheap', CALLS.filter(function (c) { return c.label.indexOf('mason: ') === 0 && (c.opts.model !== 'haiku' || c.opts.effort !== 'low') }), [])
  eq('briefs are built with their models', [calls('build: A/B1')[0].opts.model, calls('build: A/B2')[0].opts.model], ['haiku', 'sonnet'])
})

test('no findings: one step saves the review and finishes', async function () {
  setup([task('A')])
  await runScript()
  eq('tail', keys().slice(-4), ['check-task A', 'review code: A', 'finish-task A', 'read docs'])
  eq('review', fed(prompt('finish-task A'), 'save-review'), { findings: 0, fixes: [], open: [] })
  has('then finish and status', prompt('finish-task A'), "mason run finish-task --run '/runs/R' --task A < /dev/null\nmason run status --run '/runs/R'")
})

test('long checks are waited for until they end', async function () {
  setup([task('A')])
  await runScript()
  has('wave prints its end', prompt('check-wave A'), 'echo "the command ended: $?"')
  has('wave waits for it', prompt('check-wave A'), "until grep -q '^the command ended:'")
  has('task prints its end', prompt('check-task A'), 'echo "the command ended: $?"')
  has('task waits for it', prompt('check-task A'), "until grep -q '^the command ended:'")
})

test('slow tests that fail are a finding, and still failing an open item', async function () {
  setup([task('A', { slow: ['failed', 'stopped'], fixes: [{ id: 'F1', wave: 1 }] })])
  await runScript()
  has('a finding', prompt('plan fixes: A'), 'the slow tests failed')
  has('where the output is', prompt('plan fixes: A'), '/runs/R/tasks/A/check.json')
  eq('open item', WORLD.tasks.A.open.map(function (o) { return [o.from, o.severity, /stopped at their time limit/.test(o.text)] }), [['slow_tests', 'high', true]])
  eq('finished', WORLD.tasks.A.status, 'finished')
})

// ---- the criteria of the task that skips fixes for wording ----

var WORDING = [{ severity: 'medium', text: 'say it shorter', file: 'a.go', kind: 'wording' }, { severity: 'low', text: 'prefer another name', file: 'b.go', kind: 'wording' }]

test('The code review says what kind each finding is', async function () {
  setup([task('A')])
  await runScript()
  var items = function (key) { return calls(key)[0].opts.schema.properties.findings.items }
  var code = items('review code: A')
  eq('required', code.required.indexOf('kind') >= 0, true)
  eq('three kinds', code.properties.kind.enum, ['fault', 'test_gap', 'wording'])
  eq('none for the plan', [items('review plan: A').properties.kind, items('review plan: A').required.indexOf('kind')], [undefined, -1])
})

test('Only wording or taste', async function () {
  setup([task('A', { findings: WORDING, fixes: [{ id: 'F1', wave: 1 }] })])
  await runScript()
  eq('no fixes planned or built', keys().slice(keys().indexOf('check-task A')), ['check-task A', 'review code: A', 'finish-task A', 'read docs'])
  eq('one check', calls('check-task A').length, 1)
  eq('finished', WORLD.tasks.A.status, 'finished')
  eq('saved', WORLD.tasks.A.review, { findings: 2, fixes: [], open: [
    { from: 'code_review', severity: 'medium', text: 'say it shorter (a.go)' },
    { from: 'code_review', severity: 'low', text: 'prefer another name (b.go)' }] })
})

test('One finding that isn\'t wording or taste', async function () {
  var others = [{ severity: 'low', text: 'it drops a row', file: 'c.go', kind: 'fault' }, { severity: 'low', text: 'no test for an empty list', file: 'c_test.go', kind: 'test_gap' }]
  for (var i = 0; i < others.length; i++) {
    setup([task('A', { findings: WORDING.concat(others[i]), fixes: [{ id: 'F1', wave: 1 }] })])
    await runScript()
    var asked = prompt('plan fixes: A')
    ;['say it shorter', 'prefer another name', others[i].text].forEach(function (t) { has('given ' + t, asked, t) })
  }
})

test('A slow test failed and the rest is wording', async function () {
  var ends = [['failed', 'the slow tests failed'], ['stopped', 'stopped at their time limit']]
  for (var i = 0; i < ends.length; i++) {
    setup([task('A', { findings: WORDING, fixes: [{ id: 'F1', wave: 1 }], slow: [ends[i][0]] })])
    await runScript()
    var asked = prompt('plan fixes: A')
    ;['say it shorter', 'prefer another name', ends[i][1]].forEach(function (t) { has('given ' + t, asked, t) })
    eq('a round of fixes', calls('build: A/F1').length, 1)
  }
})

test('a full suite broken by the fixes gets its own repair, then stops', async function () {
  setup([task('A', { findings: [FINDING], fixes: [{ id: 'F1', wave: 1 }], suite: [false, true, false, false] })])
  await runScript()
  eq('repairs', [labels('repair').length, WORLD.tasks.A.reason], [2, 'code_broken'])
})

// ---- taking a run up again ----

test('a task in planning is planned and reviewed again', async function () {
  setup([task('A', { status: 'planning' })])
  await runScript()
  eq('from the plan', keys().slice(0, 3), ['plan: A', 'review plan: A', 'save-plan A'])
})

test('a waiting task is planned', async function () {
  setup([task('A', { status: 'finished' }), task('B')])
  await runScript()
  eq('the finished one is left', keys()[0], 'plan: B')
})

test('a building task builds its remaining briefs, with no new plan', async function () {
  setup([task('A', { status: 'building', briefs: TWO_WAVES, done: { B1: true, B3: true } })])
  await runScript()
  eq('rest', keys().slice(0, 4), ['build: A/B2', 'check-wave A', 'build: A/B4', 'check-wave A'])
  eq('no plan', labels('plan').length + labels('fix plan').length, 0)
})

test('a task in review is checked and reviewed', async function () {
  setup([task('A', { status: 'in_review' })])
  await runScript()
  eq('from the check', keys(), ['check-task A', 'review code: A', 'finish-task A', 'read docs'])
})

// ---- the criteria of the task that saves a clean plan with a command step ----

var REFUSAL = "cannot save the plan: two briefs of a wave share a file"
var SAVE_DRAFT = "mason run save-plan --run '/runs/R' --task A < '/runs/R/tasks/A/plan-draft.json'"

test('A clean plan is saved by a command step', async function () {
  setup([task('A', { briefs: TWO_WAVES })])
  await runScript()
  eq('one step, no planner to save', [calls('save-plan A').length, labels('fix plan').length], [1, 0])
  has('saves the draft', prompt('save-plan A'), SAVE_DRAFT + "\nmason run status --run '/runs/R'")
  eq('waves', keys().slice(keys().indexOf('save-plan A'), keys().indexOf('check-task A')), ['save-plan A', 'begin-build A', 'build: A/B1', 'build: A/B2', 'check-wave A', 'build: A/B3', 'build: A/B4', 'check-wave A'])
  eq('models', ['B1', 'B2', 'B3', 'B4'].map(function (b) { return calls('build: A/' + b)[0].opts.model }), ['haiku', 'sonnet', 'sonnet', 'sonnet'])
})

test('A plan with findings still goes to the planner', async function () {
  setup([task('A', { planFindings: [FINDING] })])
  await runScript()
  has('given the findings', prompt('fix plan: A'), 'it leaks')
  has('and saves', prompt('fix plan: A'), SAVE_DRAFT)
  eq('no command step saves it', calls('save-plan A').length, 0)
})

test('A refused save goes to the planner', async function () {
  setup([task('A', { refuses: REFUSAL, fixed: [{ id: 'C1', wave: 1, model: 'haiku' }] })])
  await runScript()
  eq('one step, one planner, one review', [calls('save-plan A').length, labels('fix plan').length, labels('review plan').length], [1, 1, 1])
  has('given what was refused', prompt('fix plan: A'), REFUSAL)
  has('and saves', prompt('fix plan: A'), SAVE_DRAFT)
  has('corrects only that', prompt('fix plan: A'), 'Correct only what the save refused')
  eq("built from the planner's briefs", labels('build'), ['build: A/C1'])
  eq('finished', WORLD.tasks.A.status, 'finished')
})

test('A command step that failed is not a refusal', async function () {
  setup([task('A')])
  REPLIES['save-plan A'] = [null]
  await runScript()
  eq('tried again, no planner', [calls('save-plan A').length, labels('fix plan').length, WORLD.tasks.A.status], [2, 0, 'finished'])
  setup([task('A')])
  REPLIES['save-plan A'] = [null, { ok: true, problem: '', status: 'planning', briefs: [], refused: ' ' }]
  await runScript()
  eq('then stops, no planner', [calls('save-plan A').length, labels('fix plan').length, WORLD.tasks.A.reason], [2, 0, 'step_failed_twice'])
})

test('a save that took but gave no result is not a refusal', async function () {
  setup([task('A', { briefs: TWO_WAVES })])
  REPLIES['save-plan A'] = ['lost']
  await runScript()
  eq('tried again, no planner', [calls('save-plan A').length, labels('fix plan').length], [2, 0])
  eq('the saved briefs are built', labels('build'), ['build: A/B1', 'build: A/B2', 'build: A/B3', 'build: A/B4'])
  eq('finished', WORLD.tasks.A.status, 'finished')
})

// ---- beginning a task's building ----

test('a planned task is built with no planner and no review', async function () {
  setup([task('A', { status: 'planned', briefs: TWO_WAVES })])
  await runScript()
  eq('from the beginning of the build', keys().slice(0, 4), ['begin-build A', 'build: A/B1', 'build: A/B2', 'check-wave A'])
  eq('no plan, no review of one', labels('plan').length + labels('review plan').length + labels('fix plan').length + calls('save-plan A').length, 0)
  eq('finished', WORLD.tasks.A.status, 'finished')
})

test('the build begins after the save and before the first brief', async function () {
  setup([task('A')])
  await runScript()
  eq('order', keys().slice(keys().indexOf('save-plan A'), keys().indexOf('check-wave A')), ['save-plan A', 'begin-build A', 'build: A/B1'])
  has('begins, then reads the run', prompt('begin-build A'), "mason run begin-build --run '/runs/R' --task A\nmason run status --run '/runs/R'")
})

test('a begin-build that took but gave no result is tried again', async function () {
  setup([task('A', { briefs: TWO_WAVES })])
  REPLIES['begin-build A'] = ['lost']
  await runScript()
  eq('twice', calls('begin-build A').length, 2)
  eq('the briefs are built once', labels('build'), ['build: A/B1', 'build: A/B2', 'build: A/B3', 'build: A/B4'])
  eq('finished', WORLD.tasks.A.status, 'finished')
})

test('a begin-build that leaves no building task with briefs is no result', async function () {
  var answers = [{ status: 'planned', briefs: [briefOf({ id: 'B1', wave: 1 })] }, { status: 'building', briefs: [] }]
  for (var i = 0; i < answers.length; i++) {
    setup([task('A')])
    REPLIES['begin-build A'] = [{ ok: true, problem: '', status: answers[i].status, briefs: answers[i].briefs, changed: [] }]
    await runScript()
    eq('tried again ' + i, [calls('begin-build A').length, calls('build: A/B1').length, WORLD.tasks.A.status], [2, 1, 'finished'])
  }
})

test('a planned task whose build cannot begin is stopped without being begun again', async function () {
  setup([task('A', { status: 'planned' })])
  REPLIES['begin-build A'] = [null, null]
  await runScript()
  eq('stopped', [WORLD.tasks.A.status, WORLD.tasks.A.reason], ['stopped', 'step_failed_twice'])
  eq('no begin-task', prompt('stop-task A').indexOf('begin-task'), -1)
})

// ---- checking a plan whose files have changed ----

// no brief of the task had started when its check ended
function checkedFirst(t) {
  var first = EVENTS.filter(function (e) { return e.indexOf('start build: ' + t + '/') === 0 })[0]
  eq('checked before any brief of ' + t, at('end check plan: ' + t) < at(first), true)
}

test('A file the plan names has changed', async function () {
  setup([task('A'), task('B', { checked: [{ id: 'C1', wave: 1, model: 'haiku' }] })])
  hold('build: A/B1', 'end save-plan B')
  when('end finish-task A', function () { WORLD.tasks.B.changed = ['a'] })
  var r = await runScript()
  eq('planned ahead', at('end save-plan B') < at('end build: A/B1'), true)
  var asked = prompt('check plan: B')
  ;['This is build run R', 'Task: B, its folder /runs/R/tasks/B', 'Mode: check', '/runs/R/tasks/B/plan.json', '`planCheck` in /runs/R/tasks/B/state.json', "mason run save-plan --run '/runs/R' --task B < '/runs/R/tasks/B/plan-draft.json'", "each saved brief's id, wave, title and model"].forEach(function (f) { has('the planner is told: ' + f, asked, f) })
  eq('no other task is named', asked.indexOf('is being built'), -1)
  eq('the planner', [calls('check plan: B')[0].opts.agentType, labels('check plan')], ['foreman:run-planner', ['check plan: B']])
  checkedFirst('B')
  eq('begun after the check', keys().filter(function (k) { return k === 'begin-build B' || k === 'check plan: B' }), ['begin-build B', 'check plan: B', 'begin-build B'])
  eq('built from what the planner left', labels('build').slice(1), ['build: B/C1'])
  eq('one review of the plan', calls('review plan: B').length, 1)
  eq('finished', [r.ok, WORLD.tasks.B.status], [true, 'finished'])
  has('the step asks what changed', prompt('begin-build B'), '`changed`')
})

test('The change came while the plan was being made', async function () {
  setup([task('A')])
  when('end review plan: A', function () { WORLD.tasks.A.changed = ['a'] })
  await runScript()
  eq('between the draft and the save', at('end plan: A') < at('end review plan: A') && at('end review plan: A') < at('start save-plan A'), true)
  eq('checked once', labels('check plan'), ['check plan: A'])
  checkedFirst('A')
  eq('finished', WORLD.tasks.A.status, 'finished')
})

test('No file the plan names has changed', async function () {
  setup([task('A'), task('B')])
  hold('build: A/B1', 'end save-plan B')
  await runScript()
  eq('no check, one begin-build', [labels('check plan').length, calls('begin-build B').length, labels('fix plan').length], [0, 1, 0])
  eq('built as saved', [labels('build'), WORLD.tasks.B.status], [['build: A/B1', 'build: B/B1'], 'finished'])
})

test('A plan kept from before the run was started again', async function () {
  setup([task('A', { status: 'building' }), task('B', { status: 'planned', blockedBy: ['A'] })])
  when('end finish-task A', function () { WORLD.tasks.B.changed = ['a'] })
  await runScript()
  eq('checked, not planned again', [labels('check plan'), labels('plan').length, labels('review plan').length], [['check plan: B'], 0, 0])
  checkedFirst('B')
  eq('both finished', [WORLD.tasks.A.status, WORLD.tasks.B.status], ['finished', 'finished'])
})

test('a check that fails twice or stops the task builds nothing', async function () {
  var cases = [{ replies: [null, null], reason: 'step_failed_twice', calls: 2 }, { stop: { at: 'check plan', reason: 'contradicts_accepted', detail: 'x' }, reason: 'contradicts_accepted', calls: 1 }]
  for (var i = 0; i < cases.length; i++) {
    setup([task('A', { status: 'planned', changed: ['a'], stop: cases[i].stop }), task('B')])
    REPLIES['check plan: A'] = cases[i].replies
    var r = await runScript()
    eq('stopped ' + i, [r.ok, calls('check plan: A').length, WORLD.tasks.A.reason, WORLD.tasks.B.status], [true, cases[i].calls, cases[i].reason, 'finished'])
    eq('no brief ' + i, calls('build: A/B1').length, 0)
    eq('no begin-task ' + i, prompt('stop-task A').indexOf('begin-task'), -1)
  }
})

test('a check that saved nothing builds nothing', async function () {
  setup([task('A', { status: 'planned', changed: ['a'] })])
  REPLIES['check plan: A'] = [{ ok: true, problem: '', briefs: [briefOf({ id: 'B1', wave: 1 })] }]
  await runScript()
  eq('one check, begin-build tried twice more', [calls('check plan: A').length, calls('begin-build A').length], [1, 3])
  eq('nothing built', [labels('build').length, WORLD.tasks.A.reason], [0, 'step_failed_twice'])
})

test('a part-built task gets no check', async function () {
  setup([task('A', { status: 'building', briefs: TWO_WAVES, done: { B1: true }, changed: ['a'] })])
  await runScript()
  eq('no check, no begin', [labels('check plan').length, calls('begin-build A').length, WORLD.tasks.A.status], [0, 0, 'finished'])
})

// ---- the command agent ----

var COMMAND_AGENT = 'foreman:command-runner'
var COMMAND_STEPS = ['save-plan', 'begin-build', 'check-wave', 'check-task', 'finish-task', 'stop-task']
function agentOf(c) { return [c.opts.agentType, c.opts.model] }

test('Every command step runs on Haiku', async function () {
  setup([task('A'), task('B', { suite: [false, false] })])
  await runScript()
  eq('one finishes, one stops', [WORLD.tasks.A.status, WORLD.tasks.B.status], ['finished', 'stopped'])
  var steps = CALLS.filter(function (c) { return c.label.indexOf('mason: ') === 0 })
  COMMAND_STEPS.forEach(function (s) {
    eq('ran ' + s, steps.some(function (c) { return c.key.indexOf(s + ' ') === 0 }), true)
  })
  steps.forEach(function (c) { eq(c.key, agentOf(c), [COMMAND_AGENT, 'haiku']) })
})

test('A command step tried again is still on Haiku', async function () {
  for (var i = 0; i < COMMAND_STEPS.length; i++) {
    var key = COMMAND_STEPS[i] + ' A'
    // only a task that stops has a stop-task step
    setup([task('A', { suite: COMMAND_STEPS[i] === 'stop-task' ? [false, false] : [] })])
    REPLIES[key] = [null]
    await runScript()
    eq('both tries of ' + key, calls(key).slice(0, 2).map(agentOf), [[COMMAND_AGENT, 'haiku'], [COMMAND_AGENT, 'haiku']])
    has('the second is a retry of ' + key, prompt(key, 1), 'An earlier try')
  }
})

test('Agents that think are not moved to it', async function () {
  var t = fourBriefs()
  t.suite = [false, true]
  setup([t], { unwritten: true })
  await runScript()
  var thought = ['write tasks', 'plan: A', 'review plan: A', 'fix plan: A', 'build: A/B1', 'repair: A', 'review code: A', 'plan fixes: A', 'build: A/F1']
  thought.forEach(function (key) {
    eq('happened: ' + key, calls(key).length, 1)
    eq(key, calls(key).filter(function (c) { return c.opts.agentType === COMMAND_AGENT }).length, 0)
  })
})

test('The command agent has only Bash', async function () {
  // no tools setting would allow every tool, so it has to be there
  var settings = (COMMAND_RUNNER_MD.match(/^---\n([\s\S]*?)\n---\n/) || ['', ''])[1]
  var tools = (settings.match(/^tools:(.*)$/m) || ['', ''])[1]
  eq('tools allowed', tools.split(',').map(function (s) { return s.trim() }), ['Bash'])
})

// ---- a call with no result ----

test('each way of giving no result is made once more', async function () {
  var ways = [null, 'throw', { ok: false, problem: 'ran out of turns' }, { ok: false, problem: '', stop: { reason: 'too_hard', detail: 'x' }, briefs: [] }, { ok: true, problem: '', stop: { reason: 'code_broken', detail: 'x' }, briefs: [] }]
  for (var i = 0; i < ways.length; i++) {
    setup([task('A')])
    REPLIES['plan: A'] = [ways[i]]
    await runScript()
    eq('once more ' + i, [calls('plan: A').length, WORLD.tasks.A.status], [2, 'finished'])
    has('told of the earlier try ' + i, prompt('plan: A', 1), 'An earlier try')
    setup([task('A')])
    REPLIES['plan: A'] = [ways[i], ways[i]]
    await runScript()
    eq('then stops ' + i, [calls('plan: A').length, WORLD.tasks.A.reason], [2, 'step_failed_twice'])
  }
})

test('a review that says ok is false keeps its findings', async function () {
  var found = { ok: false, problem: 'the plan is not fine', findings: [{ severity: 'high', text: 'loses the world', file: 'a.go' }] }
  setup([task('A')])
  REPLIES['review plan: A'] = [found]
  REPLIES['review code: A'] = [found]
  await runScript()
  eq('each review once', [labels('review plan').length, labels('review code').length], [1, 1])
  has('to the plan', prompt('fix plan: A'), 'loses the world')
  has('to the fixes', prompt('plan fixes: A'), 'loses the world')
  eq('status', WORLD.tasks.A.status, 'finished')
})

test('every call is made once more, then stops its task', async function () {
  var all = [['plan: A', 'the plan'], ['review plan: A', "the plan's review"], ['fix plan: A', 'fixing and saving the plan'], ['save-plan A', 'save-plan'], ['begin-build A', 'begin-build'], ['build: A/B1', 'brief B1'], ['check-task A', 'check-task'], ['repair: A', 'the repair'], ['review code: A', 'the code review'], ['plan fixes: A', 'the fix briefs'], ['build: A/F1', 'brief F1'], ['finish-task A', 'finish-task'], ['check plan: A', 'checking the plan']]
  for (var i = 0; i < all.length; i++) {
    var planFindings = all[i][0] === 'save-plan A' ? [] : [FINDING]
    setup([task('A', { planFindings: planFindings, findings: [FINDING], fixes: [{ id: 'F1', wave: 1 }], suite: [false], changed: all[i][0] === 'check plan: A' ? ['a'] : [] }), task('B')])
    REPLIES[all[i][0]] = [null, null]
    var r = await runScript()
    eq('ok ' + all[i][0], [r.ok, calls(all[i][0]).length, WORLD.tasks.A.reason, WORLD.tasks.B.status], [true, 2, 'step_failed_twice', 'finished'])
    has('named ' + all[i][0], WORLD.tasks.A.detail, all[i][1])
  }
})

test('a plan saved with no briefs is no result', async function () {
  setup([task('A', { planFindings: [FINDING] })])
  REPLIES['fix plan: A'] = [{ ok: true, problem: '', briefs: [] }]
  await runScript()
  eq('again', calls('fix plan: A').length, 2)
  setup([task('A')])
  REPLIES['save-plan A'] = [{ ok: true, problem: '', status: 'planned', briefs: [], refused: '' }]
  await runScript()
  eq('saved again, no planner, brief built', [calls('save-plan A').length, labels('fix plan').length, calls('build: A/B1').length, WORLD.tasks.A.status], [2, 0, 1, 'finished'])
})

test('a finish or a stop that did not take is no result', async function () {
  setup([task('A')])
  REPLIES['finish-task A'] = [{ ok: true, problem: '', status: 'in_review', next: 'A' }]
  await runScript()
  eq('again', [calls('finish-task A').length, WORLD.tasks.A.status], [2, 'finished'])
})

test('a check of a wave names its wave and try, so it can be run again', async function () {
  setup([task('A', { briefs: TWO_WAVES, fails: { B1: 1 } })])
  REPLIES['check-wave A'] = [null]
  await runScript()
  var asked = calls('check-wave A').map(function (c) { return c.prompt.match(/--wave \d+ --try \d+/)[0] })
  eq('the same again, then the second try and the next wave', asked, ['--wave 1 --try 1', '--wave 1 --try 1', '--wave 1 --try 2', '--wave 2 --try 1'])
  eq('no words of its own for the second go', prompt('check-wave A', 1).indexOf("don't run the command"), -1)
})

test('findings that lead to no fix brief need no second check', async function () {
  setup([task('A', { findings: [FINDING], slow: ['failed'] })])
  await runScript()
  eq('tail', keys().slice(keys().indexOf('check-task A')), ['check-task A', 'review code: A', 'plan fixes: A', 'finish-task A', 'read docs'])
  eq('the slow tests are left open', WORLD.tasks.A.open.map(function (o) { return o.from }), ['slow_tests'])
})

test('a wave ends before its task is stopped', async function () {
  setup([task('A', { briefs: TWO_WAVES })])
  REPLIES['build: A/B1'] = [null, null]
  await runScript()
  eq('the other brief ended first', at('end build: A/B2') < at('start stop-task A'), true)
})

test('a stop that fails twice ends the run, saying so', async function () {
  setup([task('A', { suite: [false, false] }), task('B')])
  REPLIES['stop-task A'] = [null, null]
  var r = await runScript()
  eq('not ok', r.ok, false)
  has('says so', r.problem, 'A could not be stopped')
  eq('nothing more', calls('begin-build B').length, 0)
})

test('writing the tasks that fails twice ends the run', async function () {
  setup([task('A')], { unwritten: true })
  REPLIES['write tasks'] = [null, { ok: true, problem: '', next: '' }]
  var r = await runScript()
  eq('ends', [r.ok, keys()], [false, ['write tasks', 'write tasks']])
  has('says so', r.problem, 'writing the tasks failed twice')
})

// ---- planning the next task while the current one is built ----

// the tasks in the order their building, checking and fixing started
function writers() {
  return EVENTS.filter(function (e) { return /^start (build: |repair: |check-wave |check-task |plan fixes: )/.test(e) })
    .map(function (e) { return e.split(' ').pop().split('/')[0] })
    .filter(function (t, i, all) { return t !== all[i - 1] })
}

var BEING_BUILT = 'Task A is being built in the worktree now'

test('The next plan is made while the current task is built', async function () {
  setup([task('A'), task('B')])
  hold('build: A/B1', 'end save-plan B')
  var r = await runScript()
  eq('planning starts once building has', at('end begin-build A') < at('start plan: B'), true)
  eq('saved while the brief is under way', at('end save-plan B') < at('end build: A/B1'), true)
  eq('not begun until the first has finished', at('end finish-task A') < at('start begin-build B'), true)
  eq('planned once, then built', [labels('plan'), r.ok, WORLD.tasks.B.status], [['plan: A', 'plan: B'], true, 'finished'])
  var states = ['building', 'in_review']
  for (var i = 0; i < states.length; i++) {
    setup([task('A', { status: states[i] }), task('B')])
    hold('check-task A', 'end save-plan B')
    await runScript()
    eq('at once for a task taken up ' + states[i], at('end save-plan B') < at('end finish-task A'), true)
  }
})

test('The next task is blocked by the one being built', async function () {
  setup([task('A'), task('B', { blockedBy: ['A'] })])
  hold('build: A/B1', 'end save-plan B')
  await runScript()
  eq('planned beside it', at('end save-plan B') < at('start finish-task A'), true)
  eq('built after it', at('end finish-task A') < at('start build: B/B1'), true)
  eq('both finished', [WORLD.tasks.A.status, WORLD.tasks.B.status], ['finished', 'finished'])
})

test('Only one task writes code', async function () {
  var spec = function () { return { briefs: TWO_WAVES, suite: [false, true], findings: [FINDING], fixes: [{ id: 'F1', wave: 1 }] } }
  setup([task('A', spec()), task('B', spec()), task('C', spec())])
  await runScript()
  eq('briefs, repairs, checks and fixes, one task after another', writers(), ['A', 'B', 'C'])
  eq('each was repaired and fixed', [labels('repair').length, labels('plan fixes').length], [3, 3])
})

test('No more than one task ahead', async function () {
  setup([task('A'), task('B'), task('C')])
  hold('build: A/B1', 'end save-plan B')
  await runScript()
  eq('the third waits for the first to finish', at('end finish-task A') < at('start plan: C'), true)
  eq('and is planned while the second is built', at('end begin-build B') < at('start plan: C'), true)
})

test('A plan that waits on a stopped task doesn\'t count', async function () {
  setup([task('A', { suite: [false, false] }), task('B', { blockedBy: ['A'] }), task('C'), task('D')])
  hold('check-task A', 'end save-plan B')
  hold('build: C/B1', 'end save-plan D')
  await runScript()
  eq('another is planned ahead', at('end save-plan D') < at('start finish-task C'), true)
  eq('the rest are built', [WORLD.tasks.C.status, WORLD.tasks.D.status], ['finished', 'finished'])
})

test('A plan that waits on a stopped task is kept', async function () {
  setup([task('A', { suite: [false, false] }), task('B', { blockedBy: ['A'] }), task('C')])
  hold('check-task A', 'end save-plan B')
  var r = await runScript()
  eq('neither stopped nor begun', [calls('stop-task B').length, calls('begin-build B').length, WORLD.tasks.B.status], [0, 0, 'planned'])
  eq('planned once', [calls('plan: B').length, r.ok], [1, true])
})

test('The task planned ahead stops', async function () {
  setup([task('A'), task('B', { stop: { at: 'plan', reason: 'past_scope', detail: 'x' } }), task('C')])
  hold('check-task A', 'end save-plan C')
  var r = await runScript()
  eq('stopped as any task', [r.ok, WORLD.tasks.B.status, WORLD.tasks.B.reason], [true, 'stopped', 'past_scope'])
  has('begun so it can be stopped', prompt('stop-task B'), 'mason run begin-task')
  eq('the one after it is planned while the first is built', at('end save-plan C') < at('start finish-task A'), true)
  has('told what is being built', prompt('plan: C'), BEING_BUILT)
  eq('the others finish', [WORLD.tasks.A.status, WORLD.tasks.C.status, calls('plan: C').length], ['finished', 'finished', 1])
})

test('A run cut off with two tasks under way: reviewed and saved', async function () {
  setup([task('A', { status: 'building', briefs: TWO_WAVES, done: { B1: true } }), task('B', { status: 'planned' })])
  await runScript()
  eq('not planned again', labels('plan').length + labels('review plan').length + labels('fix plan').length + calls('save-plan B').length, 0)
  eq('built from its plan after the first', at('end finish-task A') < at('start begin-build B'), true)
  eq('both finished', [WORLD.tasks.A.status, WORLD.tasks.B.status], ['finished', 'finished'])
})

test('A run cut off with two tasks under way: not yet saved', async function () {
  setup([task('A', { status: 'building' }), task('B', { status: 'planning' })])
  await runScript()
  eq('planned and reviewed from the start', keys().filter(function (k) { return / B$|: B$/.test(k) }).slice(0, 4), ['plan: B', 'review plan: B', 'save-plan B', 'begin-build B'])
  has('beside the task being built', prompt('plan: B'), BEING_BUILT)
})

test('A task planned ahead is reviewed on its own commits', async function () {
  setup([task('A'), task('B')])
  hold('build: A/B1', 'end save-plan B')
  await runScript()
  eq('planned ahead', at('end save-plan B') < at('end build: A/B1'), true)
  has('its own commits', prompt('review code: B'), "--grep='^Brief: B/' c0..HEAD")
  eq('not the other\'s', prompt('review code: B').indexOf('Brief: A/'), -1)
})

test('building waits for a plan that isn\'t ready', async function () {
  setup([task('A'), task('B')])
  hold('review plan: B', 'end finish-task A')
  await runScript()
  eq('saved, then begun', at('end save-plan B') < at('start begin-build B'), true)
  eq('not planned twice', [calls('plan: B').length, WORLD.tasks.B.status], [1, 'finished'])
})

test('a task planned ahead that can\'t be stopped lets the current one finish, then fails the run', async function () {
  setup([task('A'), task('B', { stop: { at: 'plan', reason: 'past_scope', detail: 'x' } }), task('C')])
  REPLIES['stop-task B'] = [null, null]
  var r = await runScript()
  eq('not ok', r.ok, false)
  has('says so', r.problem, 'B could not be stopped')
  eq('the current one finished, nothing new', [WORLD.tasks.A.status, calls('plan: C').length, calls('begin-build C').length], ['finished', 0, 0])
})

test('a current task that can\'t be stopped waits for the planner', async function () {
  setup([task('A', { suite: [false, false] }), task('B')])
  REPLIES['stop-task A'] = [null, null]
  hold('plan: B', 'start stop-task A')
  var r = await runScript()
  eq('not ok', r.ok, false)
  eq('the plan was saved before the run ended', [EVENTS.indexOf('end save-plan B') >= 0, WORLD.tasks.B.status], [true, 'planned'])
})

test('a task that never began is left waiting when the current one stops', async function () {
  setup([task('A', { suite: [false, false] }), task('B', { blockedBy: ['A'] }), task('C')])
  hold('plan: B', 'end stop-task A')
  var r = await runScript()
  eq('ok', [r.ok, r.problem], [true, ''])
  eq('left waiting, never built', [WORLD.tasks.B.status, calls('begin-build B').length], ['waiting', 0])
  eq('the free one is built', [WORLD.tasks.A.status, WORLD.tasks.C.status], ['stopped', 'finished'])
})

test('no task is skipped when a stop crosses the current one\'s finish', async function () {
  setup([task('A'), task('B', { stop: { at: 'plan', reason: 'past_scope', detail: 'x' } }), task('C'), task('D', { blockedBy: ['C'] })])
  hold('stop-task B', 'end finish-task A')
  late('finish-task A', 'answer stop-task B')
  var r = await runScript()
  eq('ok', [r.ok, r.problem], [true, ''])
  eq('planned in order, once each', [labels('plan'), at('start plan: C') < at('start plan: D')], [['plan: A', 'plan: B', 'plan: C', 'plan: D'], true])
  eq('the others finish', [WORLD.tasks.A.status, WORLD.tasks.C.status, WORLD.tasks.D.status], ['finished', 'finished', 'finished'])
})

test('answers that cross are settled by asking once', async function () {
  setup([task('A'), task('B', { stop: { at: 'plan', reason: 'past_scope', detail: 'x' } }), task('C')])
  hold('plan: B', 'end finish-task A')
  var r = await runScript()
  eq('ok', [r.ok, r.problem], [true, ''])
  eq('asked once', [calls('status A').length, agentOf(calls('status A')[0] || { opts: {} })], [1, [COMMAND_AGENT, 'haiku']])
  has('only the status', prompt('status A'), "mason run status --run '/runs/R'")
  eq('the current one is over, so the third is planned as the next', prompt('plan: C').indexOf('is being built'), -1)
  eq('the others finish', [WORLD.tasks.A.status, WORLD.tasks.B.status, WORLD.tasks.C.status], ['finished', 'stopped', 'finished'])
})

test('only a plan made ahead is told of the task being built', async function () {
  setup([task('A', { planFindings: [FINDING] }), task('B', { planFindings: [FINDING] })])
  await runScript()
  ;['plan: B', 'review plan: B', 'fix plan: B'].forEach(function (key) {
    ;[BEING_BUILT, '/runs/R/tasks/A/plan.json', 'Change nothing in the worktree, by a command either'].forEach(function (f) { has(key, prompt(key), f) })
  })
  has('half-changed code is no fault', prompt('review plan: B'), 'not a fault of the plan')
  ;['plan: A', 'review plan: A', 'fix plan: A'].forEach(function (key) { eq(key, prompt(key).indexOf('is being built'), -1) })
})

// ---- the docs, once every task has had its turn ----

function report(page, text) { return { page: page, text: text } }
function docsKeys() { return keys().filter(function (k) { return /docs|correct/.test(k) }) }

test('the docs are read once, after the last task, against all the run changed', async function () {
  setup([task('A'), task('B')])
  var r = await runScript()
  eq('one read, no more', docsKeys(), ['read docs'])
  eq('last', keys()[keys().length - 1], 'read docs')
  eq('by', [calls('read docs')[0].opts.agentType, calls('read docs')[0].opts.model], ['foreman:doc-checker', 'sonnet'])
  has('the change', prompt('read docs'), 'c0..HEAD')
  has('the worktree', prompt('read docs'), "The repo's folder: /wt")
  eq('result', r.docs, { seen: 'a flag is gone', corrected: [], left: [], notes: '', problem: '' })
})

test('what the run made wrong is corrected page by page, read again and committed', async function () {
  setup([task('A')], { unwritten: true })
  DOCS.reads = [[report('README.md', 'one'), report('docs/a.md', 'two'), report('README.md', 'three')], []]
  var r = await runScript()
  eq('order', docsKeys(), ['read docs', 'correct README.md', 'correct docs/a.md', 'read corrections', 'commit-docs'])
  has('a page\'s own problems', prompt('correct README.md'), '1. one\n2. three')
  eq('and no other', prompt('correct README.md').indexOf('two'), -1)
  eq('both writers end first', at('end correct README.md') < at('start read corrections') && at('end correct docs/a.md') < at('start read corrections'), true)
  has('commits', prompt('commit-docs'), 'git commit -q')
  has('and runs the suite the writer found', prompt('commit-docs'), 'if (\nmake all\n); then')
  eq('result', [r.ok, r.docs.corrected, r.docs.left, r.docs.problem], [true, ['README.md', 'docs/a.md'], [], ''])
})

test('what two rounds leave wrong goes to the person', async function () {
  setup([task('A')])
  DOCS.reads = [[report('a.md', 'one')], [report('a.md', 'still')], [report('a.md', 'yet')], []]
  var r = await runScript()
  eq('two rounds', docsKeys(), ['read docs', 'correct a.md', 'read corrections', 'correct a.md', 'read corrections', 'commit-docs'])
  has('the second is given what was left', prompt('correct a.md', 1), '1. still')
  eq('left', [r.ok, r.docs.left], [true, [report('a.md', 'yet')]])
})

test('a docs step that fails leaves the run done', async function () {
  setup([task('A')])
  REPLIES['read docs'] = [null, null]
  var r = await runScript()
  eq('done, and said', [r.ok, r.docs.problem], [true, 'the read of the docs failed twice: it returned nothing'])
  eq('nothing committed', docsKeys(), ['read docs', 'read docs'])

  setup([task('A')])
  DOCS.reads = [[report('a.md', 'one'), report('b.md', 'two')]]
  REPLIES['correct a.md'] = [null, null]
  r = await runScript()
  eq('b.md is committed and the reports are kept', [docsKeys().slice(-1), r.docs.left.length, r.docs.problem], [['commit-docs'], 2, 'correcting a page failed twice: it returned nothing'])
})

test('a suite the corrections break is said', async function () {
  setup([task('A')])
  DOCS.reads = [[report('a.md', 'one')], []]
  DOCS.suite = false
  var r = await runScript()
  eq('ok', r.ok, true)
  has('said', r.docs.problem, 'the full test suite, `make all`, fails with the docs corrected')
})

test('the docs are read only when a task has finished', async function () {
  setup([task('A', { suite: [false, false] })])
  var r = await runScript()
  eq('none finished', [docsKeys(), r.docs], [[], null])

  setup([task('A', { status: 'finished' })])
  await runScript()
  eq('a run cut off before the docs', docsKeys(), ['read docs'])

  setup([task('A', { status: 'finished' }), task('B')])
  REPLIES['begin-build B'] = [null, null]
  REPLIES['stop-task B'] = [null, null]
  r = await runScript()
  eq('not when the run breaks off', [r.ok, docsKeys()], [false, []])
})

;(async function () {
  var ran = 0
  for (var i = 0; i < TESTS.length; i++) {
    if (ONLY && !new RegExp(ONLY).test(TESTS[i].name)) continue
    CURRENT = TESTS[i].name
    ran++
    try { await TESTS[i].fn() } catch (e) { FAILS++; print('FAIL ' + CURRENT + ': ' + e.message + '\n' + e.stack) }
  }
  if (!FAILS) print('workflowtest: all ' + ran + ' passed')
})()
