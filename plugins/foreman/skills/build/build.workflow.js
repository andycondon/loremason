export const meta = {
  name: 'foreman-build',
  description: 'Build a product from an accepted PRD: write and accept its tasks, then plan, build, test, review and fix each task in build order',
  phases: [
    { title: 'Write tasks', detail: 'split the PRD into tasks in build order, draft, review and accept them, save the symbol table' },
    { title: 'Build', detail: 'per task: plan, waves, slow tests, review, fix' },
  ],
}

const I = args
const ACTOR = 'run:' + I.runID

const HEAD = (stageFolder) => `Run context:
- PRD: ${I.prd}
- product: ${I.product}, its folder ${I.productFolder}
- workspace: ${I.workspace}
- run: ${I.runID}, its folder ${I.runFolder}
- base commit: ${I.baseCommit}
- stage folder: ${stageFolder}
Run mason with LOREMASON_WORKSPACE=${I.workspace}. The run asks the person nothing.`

const OK = { ok: { type: 'boolean' }, problem: { type: 'string' } }
const obj = (props, required) => ({ type: 'object', properties: { ...OK, ...props }, required: ['ok', 'problem', ...(required || [])] })
const STR = { type: 'string' }
const STRS = { type: 'array', items: STR }

const S = {
  step: obj({}),
  outlines: obj({
    initiative: STR,
    outlines: { type: 'array', items: { type: 'object', properties: { title: STR, requirements: STRS, dependsOn: STRS }, required: ['title', 'requirements'] } },
  }, ['initiative', 'outlines']),
  draft: obj({ task: STR }, ['task']),
  taskReview: obj({ verdict: STR, findings: STRS }, ['verdict', 'findings']),
  accept: obj({ accepted: { type: 'boolean' } }, ['accepted']),
  finish: obj({ tasks: STRS, symbolsCommand: STR }, ['tasks', 'symbolsCommand']),
  fresh: obj({ taskStart: STR, branch: STR, trailer: STR }, ['taskStart', 'branch', 'trailer']),
  plan: obj({
    briefs: { type: 'array', items: { type: 'object', properties: { id: STR, wave: { type: 'number' }, title: STR, brief: STR }, required: ['id', 'wave', 'title', 'brief'] } },
    gaps: STRS,
  }, ['briefs', 'gaps']),
  impl: obj({ commits: STRS, departures: STRS }, ['commits', 'departures']),
  slow: obj({ summary: STR }, ['summary']),
  reviewBrief: obj({ brief: STR }, ['brief']),
  review: obj({ verdict: STR, findings: STRS }, ['verdict', 'findings']),
}

async function A(prompt, opts) {
  try { return await agent(prompt, opts) } catch (e) { log(`${opts && opts.label}: agent failed: ${e.message}`); return null }
}

// A run step: a plain agent that runs commands.
function step(label, phase, prompt, schema) {
  return A(prompt, { label, phase, schema: schema || S.step, model: 'sonnet', effort: 'low' })
}

// record writes a stage's input.json and output.json; stage agents can't write, so a run step does.
function record(stageFolder, input, output, phase) {
  return step('record ' + stageFolder.split('/').slice(-2).join('/'), phase,
    `${HEAD(stageFolder)}\n\nRun mkdir -p ${stageFolder}. Then write ${stageFolder}/input.json and ${stageFolder}/output.json, each holding exactly the JSON below, pretty-printed (two-space indent). Write the text as given; change nothing else.\n\ninput.json:\n${JSON.stringify(input === undefined ? null : input)}\n\noutput.json:\n${JSON.stringify(output === undefined ? null : output)}`)
}

const good = (r) => r && r.ok

// ---- write-tasks ----
const WT = `${I.runFolder}/write-tasks`
const accepted = []
let symbolsCommand = ''

async function writeTasks() {
  const pre = await A(`${HEAD(WT)}\n\nSplit the PRD into task outlines in build order.`,
    { label: 'pre-planner', phase: 'Write tasks', agentType: 'foreman:pre-planner', schema: S.outlines })
  if (!good(pre)) {
    await record(WT, { prd: I.prd }, pre || { ok: false, problem: 'pre-planner failed' }, 'Write tasks')
    log('write-tasks: no outlines' + (pre ? ': ' + pre.problem : ''))
    return
  }
  const stage = { outlines: pre.outlines, tasks: [] }
  for (const o of pre.outlines) {
    const entry = { title: o.title, task: null, reviews: [], accepted: false }
    stage.tasks.push(entry)
    const outline = `Outline:\n- title: ${o.title}\n- requirements to read with mason show: ${(o.requirements || []).join(', ')}\n- depends on: ${(o.dependsOn || []).join(', ') || 'nothing'}`
    const d = await A(`${HEAD(WT)}\n\nDraft one task from this outline, written as proposed.\n${outline}\nPRD: ${I.prd}\nInitiative slug: ${pre.initiative}`,
      { label: 'draft ' + o.title, phase: 'Write tasks', agentType: 'foreman:task-drafter', schema: S.draft })
    if (!good(d) || !d.task) { log(`write-tasks: no draft for "${o.title}"`); continue }
    entry.task = d.task
    let ready = false
    let findings = []
    for (let n = 1; n <= 3; n++) {
      if (n > 1) {
        const f = await A(`${HEAD(WT)}\n\nTask ${entry.task} is proposed. Apply these review findings to it in place, changing only what they name:\n${findings.join('\n')}`,
          { label: `revise ${entry.task}`, phase: 'Write tasks', agentType: 'foreman:task-drafter', schema: S.draft })
        if (!good(f)) { log(`write-tasks: ${entry.task} not revised`); break }
      }
      const r = await A(`${HEAD(WT)}\n\nReview task ${entry.task}.`,
        { label: `review ${entry.task} (${n})`, phase: 'Write tasks', agentType: 'foreman:task-reviewer', schema: S.taskReview })
      if (!good(r)) { log(`write-tasks: review of ${entry.task} failed`); break }
      entry.reviews.push({ verdict: r.verdict, findings: r.findings })
      if (r.verdict === 'ready') { ready = true; break }
      findings = r.findings
    }
    if (!ready) { log(`write-tasks: ${entry.task} not ready after review; left unaccepted`); continue }
    const acc = await step('accept ' + entry.task, 'Write tasks',
      `${HEAD(WT)}\n\nRun mason show ${entry.task}. Only if its status is proposed, run mason status accepted --by ${ACTOR} ${entry.task}, then confirm with mason show. Return accepted true when the task is accepted by this run.`, S.accept)
    if (good(acc) && acc.accepted) { entry.accepted = true; accepted.push(entry.task) }
    else log(`write-tasks: ${entry.task} not accepted by the run`)
  }
  const fin = await step('save tasks and symbols', 'Write tasks',
    `${HEAD(WT)}\n\nDo these in order.
1. Write ${WT}/tasks.json holding exactly ${JSON.stringify({ tasks: accepted })}.
2. Pick one tracked file in ${I.productFolder} that a toolset covers (try git ls-files; use the first that works). Run mason toolset ${I.product} <that file> and take the command of the tool in its tools list named symbols.
3. Run that command once with sh -c in ${I.productFolder}, saving its stdout to ${WT}/symbols.json.
If the toolset has no symbols tool, say so in problem and return an empty symbolsCommand with ok true.
Return tasks (the task IDs, as written in step 1) and symbolsCommand (the command, with ./... as it was run).`, S.finish)
  if (good(fin)) symbolsCommand = fin.symbolsCommand || ''
  if (!symbolsCommand) log('write-tasks: no symbols tool; no fresh tables')
  stage.symbolsCommand = symbolsCommand
  await record(WT, { prd: I.prd, product: I.product }, stage, 'Write tasks')
}

// ---- per task ----
async function buildTask(id, pos) {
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

  // plan
  const fresh = await step(`${id} plan setup`, 'Build',
    `${H('plan')}\n\nDo these in order.
1. taskStart: run git rev-parse HEAD in ${I.productFolder}.
2. branch: the branch checked out there (git branch --show-current).
3. trailer: the commit trailer lines ${I.product}'s development guide asks commits to end with, or the word none.
4. Fresh table: run git diff --name-only ${I.baseCommit}..HEAD in ${I.productFolder}. Keep the files a toolset covers (mason toolset ${I.product} <files>). For each package folder holding such files, run this symbols command with ./<dir> in place of ./... and merge the outputs into ${TF}/plan/fresh-symbols.json (make the folder first): ${symbolsCommand || '(none: skip this step)'}
   If nothing changed, or the command is none, write no file.
Return taskStart, branch, trailer.`, S.fresh)
  const freshPath = `${TF}/plan/fresh-symbols.json`
  let plan = null
  if (good(fresh)) {
    plan = await A(`${H('plan')}\n\nPlan task ${id}.
- task: ${id}
- workspace: ${I.workspace}
- branch: ${fresh.branch}
- commit trailer: ${fresh.trailer}
- saved symbol table: ${WT}/symbols.json
- fresh symbol table: ${freshPath} (absent when no code changed)
Return the briefs in order, each with its id, wave, title and full text.`,
      { label: `${id} plan`, phase: 'Build', agentType: 'foreman:planner', schema: S.plan })
  } else plan = { ok: false, problem: 'plan setup failed' }
  if (!await done('plan', { task: id, setup: fresh }, plan)) return { id, stages }

  // waves
  const briefs = [...plan.briefs].sort((a, b) => a.wave - b.wave)
  const wavesOut = { ok: true, problem: '', briefs: [] }
  for (const b of briefs) {
    const r = await A(`${H('waves')}\n\nImplement this step brief of task ${id}, in ${I.productFolder}, on branch ${fresh.branch}. Commit locally as you go.\n\n${b.brief}`,
      { label: `${id} ${b.id}`, phase: 'Build', agentType: 'foreman:implementer', schema: S.impl })
    wavesOut.briefs.push({ id: b.id, result: r })
    if (!good(r)) { wavesOut.ok = false; wavesOut.problem = `brief ${b.id} failed${r ? ': ' + r.problem : ''}`; break }
  }
  if (!await done('waves', { briefs: briefs.map((b) => ({ id: b.id, wave: b.wave, title: b.title })) }, wavesOut)) return { id, stages }

  // slow tests
  const slow = await step(`${id} slow tests`, 'Build',
    `${H('slow-tests')}\n\nRun ${I.product}'s slow tests in ${I.productFolder}, as its development guide names them. Put a short result in summary; ok is false when they fail.`, S.slow)
  await done('slow-tests', { productFolder: I.productFolder }, slow)

  // review
  const rb = await step(`${id} review brief`, 'Build',
    `${H('review')}\n\nBuild the brief for a reviewer of task ${id}'s change, which is ${fresh.taskStart}..HEAD in ${I.productFolder}. Read this file: the foreman:review-change skill's SKILL.md (find it with: find ~/.claude/plugins ${I.productFolder}/plugins -path '*review-change/SKILL.md'). Write the brief as that file's step 2 says, with:
- Intent: the task's Intent and Acceptance criteria from mason show ${id};
- What to read: the change ${fresh.taskStart}..HEAD in ${I.productFolder}, and its development guide;
- the checklist, word for word from that step;
- the text of the foreman:testing-method skill (its SKILL.md, find it the same way), pasted in word for word.
Return the whole brief in brief.`, S.reviewBrief)
  let rv = null
  if (good(rb)) {
    rv = await A(rb.brief, { label: `${id} review`, phase: 'Build', agentType: 'loremason:reviewer', schema: S.review })
  } else rv = { ok: false, problem: 'review brief failed' }
  await done('review', { change: fresh.taskStart + '..HEAD', brief: good(rb) ? rb.brief : null }, rv)

  // fix
  let fx = { ok: true, skipped: 'nothing to fix' }
  if (good(rv) && rv.findings.length > 0) {
    fx = await A(`${H('fix')}\n\nApply these review findings to task ${id}'s change in ${I.productFolder}, on branch ${fresh.branch}, with one commit:\n${rv.findings.join('\n')}`,
      { label: `${id} fix`, phase: 'Build', agentType: 'foreman:implementer', schema: S.impl })
  }
  await done('fix', { findings: good(rv) ? rv.findings : [] }, fx)
  return { id, stages }
}

await writeTasks()
const results = []
for (let i = 0; i < accepted.length; i++) results.push(await buildTask(accepted[i], i + 1))
return { runID: I.runID, tasks: results }
