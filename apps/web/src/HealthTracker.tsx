import { useEffect, useState, type FormEvent } from 'react'

type HealthTab = 'runs' | 'lifting' | 'bodyweight' | 'prs' | 'goals'
type WeightUnit = 'kg' | 'lb'
type DistanceUnit = 'km' | 'mi'
type GoalType = 'run_distance' | 'run_duration' | 'lift_weight' | 'bodyweight'

type RunEntry = {
  id: string
  date: string
  distance: number
  distanceUnit: DistanceUnit
  durationSeconds: number
  route: string
  notes: string
}

type LiftSet = {
  reps: number
  weight: number
  weightUnit: WeightUnit
}

type Exercise = {
  name: string
  sets: LiftSet[]
}

type Workout = {
  id: string
  date: string
  notes: string
  exercises: Exercise[]
}

type BodyweightEntry = {
  id: string
  date: string
  weight: number
  weightUnit: WeightUnit
  notes: string
}

type PersonalRecord = {
  id: string
  name: string
  value: number
  unit: string
  date: string
  notes: string
  automatic: boolean
}

type Goal = {
  id: string
  title: string
  goalType: GoalType
  targetValue: number
  unit: string
  targetDate: string | null
  notes: string
  completed: boolean
}

const healthAPI = '/tasks-api/api/v1/health'
const today = () => new Date().toLocaleDateString('en-CA')
const initialExercise = (): Exercise => ({
  name: '',
  sets: [{ reps: 8, weight: 0, weightUnit: 'kg' }],
})

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const response = await fetch(url, init)
  if (!response.ok) {
    let message = `Request failed (${response.status})`
    try {
      const body: { error?: string } = await response.json()
      if (body.error) message = body.error
    } catch {
      // Keep the HTTP status if the response is not JSON.
    }
    throw new Error(message)
  }
  if (response.status === 204) return undefined as T
  return response.json() as Promise<T>
}

function dateLabel(value: string) {
  const [year, month, day] = value.split('-').map(Number)
  return new Intl.DateTimeFormat('en-CA', { month: 'short', day: 'numeric', year: 'numeric' })
    .format(new Date(year, month - 1, day, 12))
}

function durationLabel(seconds: number) {
  const hours = Math.floor(seconds / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  const remainingSeconds = seconds % 60
  return hours > 0
    ? `${hours}:${String(minutes).padStart(2, '0')}:${String(remainingSeconds).padStart(2, '0')}`
    : `${minutes}:${String(remainingSeconds).padStart(2, '0')}`
}

function HealthTracker() {
  const [tab, setTab] = useState<HealthTab>('runs')
  const [runs, setRuns] = useState<RunEntry[]>([])
  const [workouts, setWorkouts] = useState<Workout[]>([])
  const [bodyweight, setBodyweight] = useState<BodyweightEntry[]>([])
  const [records, setRecords] = useState<PersonalRecord[]>([])
  const [goals, setGoals] = useState<Goal[]>([])
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [success, setSuccess] = useState('')

  const [runDraft, setRunDraft] = useState({
    date: today(),
    distance: '',
    distanceUnit: 'km' as DistanceUnit,
    durationMinutes: '',
    route: '',
    notes: '',
  })
  const [workoutDraft, setWorkoutDraft] = useState({
    date: today(),
    notes: '',
    exercises: [initialExercise()],
  })
  const [bodyweightDraft, setBodyweightDraft] = useState({
    date: today(),
    weight: '',
    weightUnit: 'kg' as WeightUnit,
    notes: '',
  })
  const [recordDraft, setRecordDraft] = useState({
    name: '',
    value: '',
    unit: 'kg',
    date: today(),
    notes: '',
  })
  const [goalDraft, setGoalDraft] = useState({
    title: '',
    goalType: 'run_distance' as GoalType,
    targetValue: '',
    unit: 'km',
    targetDate: '',
    notes: '',
  })

  async function loadTracker() {
    setLoading(true)
    setError('')
    try {
      const [loadedRuns, loadedWorkouts, loadedBodyweight, loadedRecords, loadedGoals] = await Promise.all([
        request<RunEntry[]>(`${healthAPI}/runs`),
        request<Workout[]>(`${healthAPI}/workouts`),
        request<BodyweightEntry[]>(`${healthAPI}/bodyweight`),
        request<PersonalRecord[]>(`${healthAPI}/prs`),
        request<Goal[]>(`${healthAPI}/goals`),
      ])
      setRuns(loadedRuns)
      setWorkouts(loadedWorkouts)
      setBodyweight(loadedBodyweight)
      setRecords(loadedRecords)
      setGoals(loadedGoals)
    } catch (loadError) {
      setError(loadError instanceof Error ? loadError.message : 'Could not load health data')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void loadTracker()
  }, [])

  async function save<T>(url: string, method: 'POST' | 'PUT' | 'DELETE', payload?: unknown) {
    setSaving(true)
    setError('')
    setSuccess('')
    try {
      await request<T>(url, {
        method,
        ...(payload === undefined
          ? {}
          : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload) }),
      })
      await loadTracker()
      setSuccess(method === 'DELETE' ? 'Entry deleted.' : 'Saved.')
      return true
    } catch (saveError) {
      setError(saveError instanceof Error ? saveError.message : 'Could not save health data')
      return false
    } finally {
      setSaving(false)
    }
  }

  async function saveRun(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const { durationMinutes, ...runFields } = runDraft
    const saved = await save<RunEntry>(`${healthAPI}/runs`, 'POST', {
      ...runFields,
      distance: Number(runDraft.distance),
      durationSeconds: Math.round(Number(durationMinutes) * 60),
    })
    if (saved) setRunDraft({ date: today(), distance: '', distanceUnit: 'km', durationMinutes: '', route: '', notes: '' })
  }

  async function saveWorkout(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const saved = await save<Workout>(`${healthAPI}/workouts`, 'POST', {
      ...workoutDraft,
      exercises: workoutDraft.exercises.map((exercise) => ({
        ...exercise,
        name: exercise.name.trim(),
        sets: exercise.sets.map((set) => ({ ...set, reps: Number(set.reps), weight: Number(set.weight) })),
      })),
    })
    if (saved) setWorkoutDraft({ date: today(), notes: '', exercises: [initialExercise()] })
  }

  async function saveBodyweight(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const saved = await save<BodyweightEntry>(`${healthAPI}/bodyweight`, 'POST', {
      ...bodyweightDraft,
      weight: Number(bodyweightDraft.weight),
    })
    if (saved) setBodyweightDraft({ date: today(), weight: '', weightUnit: 'kg', notes: '' })
  }

  async function saveRecord(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const saved = await save<PersonalRecord>(`${healthAPI}/prs`, 'POST', {
      ...recordDraft,
      value: Number(recordDraft.value),
      name: recordDraft.name.trim(),
    })
    if (saved) setRecordDraft({ name: '', value: '', unit: 'kg', date: today(), notes: '' })
  }

  async function saveGoal(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const saved = await save<Goal>(`${healthAPI}/goals`, 'POST', {
      ...goalDraft,
      targetValue: Number(goalDraft.targetValue),
      targetDate: goalDraft.targetDate || null,
      title: goalDraft.title.trim(),
    })
    if (saved) setGoalDraft({ title: '', goalType: 'run_distance', targetValue: '', unit: 'km', targetDate: '', notes: '' })
  }

  function unitOptions(type: GoalType) {
    if (type === 'run_distance') return ['km', 'mi']
    if (type === 'run_duration') return ['min']
    return ['kg', 'lb']
  }

  function changeGoalType(goalType: GoalType) {
    setGoalDraft({ ...goalDraft, goalType, unit: unitOptions(goalType)[0] })
  }

  function confirmDelete(label: string, url: string) {
    if (window.confirm(`Delete ${label}?`)) void save<void>(url, 'DELETE')
  }

  function updateExercise(index: number, update: (exercise: Exercise) => Exercise) {
    setWorkoutDraft({
      ...workoutDraft,
      exercises: workoutDraft.exercises.map((exercise, exerciseIndex) =>
        exerciseIndex === index ? update(exercise) : exercise),
    })
  }

  const tabs: { id: HealthTab; label: string }[] = [
    { id: 'runs', label: 'Runs' },
    { id: 'lifting', label: 'Weightlifting' },
    { id: 'bodyweight', label: 'Bodyweight' },
    { id: 'prs', label: 'Personal records' },
    { id: 'goals', label: 'Goals' },
  ]

  return (
    <section className="panel health-panel" id="health" aria-label="Health tracker">
      <div className="panel-header">
        <div>
          <div className="eyebrow">TRAINING & PROGRESS</div>
          <h2>Health tracker</h2>
        </div>
        <span className="health-unit-hint">Choose units per entry</span>
      </div>
      <div className="health-tabs" role="tablist" aria-label="Health tracker sections">
        {tabs.map((item) => (
          <button
            key={item.id}
            type="button"
            role="tab"
            aria-selected={tab === item.id}
            className={`health-tab ${tab === item.id ? 'is-active' : ''}`}
            onClick={() => {
              setTab(item.id)
              setError('')
              setSuccess('')
            }}
          >
            {item.label}
          </button>
        ))}
      </div>

      {error && <p className="habit-error" role="alert">{error}</p>}
      {success && <p className="task-success" role="status">{success}</p>}

      {tab === 'runs' && (
        <>
          <form className="health-form" onSubmit={(event) => void saveRun(event)}>
            <label className="task-field"><span>Date</span>
              <input type="date" required value={runDraft.date} onChange={(event) => setRunDraft({ ...runDraft, date: event.target.value })} />
            </label>
            <label className="task-field"><span>Distance</span>
              <div className="health-input-unit">
                <input type="number" min="0.01" max="10000" step="0.01" required value={runDraft.distance} onChange={(event) => setRunDraft({ ...runDraft, distance: event.target.value })} />
                <select aria-label="Distance unit" value={runDraft.distanceUnit} onChange={(event) => setRunDraft({ ...runDraft, distanceUnit: event.target.value as DistanceUnit })}>
                  <option value="km">km</option><option value="mi">mi</option>
                </select>
              </div>
            </label>
            <label className="task-field"><span>Duration <small>minutes</small></span>
              <input type="number" min="0.01" max="10080" step="0.01" required value={runDraft.durationMinutes} onChange={(event) => setRunDraft({ ...runDraft, durationMinutes: event.target.value })} />
            </label>
            <label className="task-field"><span>Route <small>Optional</small></span>
              <input maxLength={200} value={runDraft.route} onChange={(event) => setRunDraft({ ...runDraft, route: event.target.value })} />
            </label>
            <label className="task-field health-wide-field"><span>Notes <small>Optional</small></span>
              <input maxLength={2000} value={runDraft.notes} onChange={(event) => setRunDraft({ ...runDraft, notes: event.target.value })} />
            </label>
            <div className="task-form-actions"><button className="primary-button" type="submit" disabled={saving}>{saving ? 'Saving…' : 'Log run'}</button></div>
          </form>
          {loading ? <p className="task-empty">Loading runs…</p> : runs.length ? (
            <div className="health-entry-list">
              {runs.map((run) => (
                <article className="health-entry" key={run.id}>
                  <div className="health-entry-main">
                    <strong>{run.distance} {run.distanceUnit}</strong>
                    <span>{durationLabel(run.durationSeconds)}</span>
                    <span>{dateLabel(run.date)}</span>
                    {run.route && <span>{run.route}</span>}
                    {run.notes && <p>{run.notes}</p>}
                  </div>
                  <button className="habit-action delete-action" type="button" disabled={saving} onClick={() => confirmDelete('this run', `${healthAPI}/runs/${run.id}`)}>Delete</button>
                </article>
              ))}
            </div>
          ) : <p className="task-empty">{error ? 'Runs could not be loaded.' : 'No runs logged yet.'}</p>}
        </>
      )}

      {tab === 'lifting' && (
        <>
          <form className="health-form health-workout-form" onSubmit={(event) => void saveWorkout(event)}>
            <label className="task-field"><span>Workout date</span>
              <input type="date" required value={workoutDraft.date} onChange={(event) => setWorkoutDraft({ ...workoutDraft, date: event.target.value })} />
            </label>
            <label className="task-field health-wide-field"><span>Notes <small>Optional</small></span>
              <input maxLength={2000} value={workoutDraft.notes} onChange={(event) => setWorkoutDraft({ ...workoutDraft, notes: event.target.value })} />
            </label>
            <div className="health-exercises">
              {workoutDraft.exercises.map((exercise, exerciseIndex) => (
                <div className="health-exercise" key={exerciseIndex}>
                  <div className="health-exercise-heading">
                    <label className="task-field"><span>Exercise</span>
                      <input maxLength={100} required value={exercise.name} placeholder="e.g. Bench press" onChange={(event) => updateExercise(exerciseIndex, (current) => ({ ...current, name: event.target.value }))} />
                    </label>
                    {workoutDraft.exercises.length > 1 && (
                      <button className="habit-action delete-action" type="button" onClick={() => setWorkoutDraft({
                        ...workoutDraft,
                        exercises: workoutDraft.exercises.filter((_, index) => index !== exerciseIndex),
                      })}>Remove</button>
                    )}
                  </div>
                  <div className="health-set-list">
                    {exercise.sets.map((set, setIndex) => (
                      <div className="health-set-row" key={setIndex}>
                        <label className="task-field"><span>Set {setIndex + 1} · reps</span>
                          <input type="number" min="1" max="1000" step="1" required value={set.reps} onChange={(event) => updateExercise(exerciseIndex, (current) => ({
                            ...current,
                            sets: current.sets.map((item, index) => index === setIndex ? { ...item, reps: Number(event.target.value) } : item),
                          }))} />
                        </label>
                        <label className="task-field"><span>Weight</span>
                          <div className="health-input-unit">
                            <input type="number" min="0" max="10000" step="0.5" required value={set.weight} onChange={(event) => updateExercise(exerciseIndex, (current) => ({
                              ...current,
                              sets: current.sets.map((item, index) => index === setIndex ? { ...item, weight: Number(event.target.value) } : item),
                            }))} />
                            <select aria-label={`Set ${setIndex + 1} weight unit`} value={set.weightUnit} onChange={(event) => updateExercise(exerciseIndex, (current) => ({
                              ...current,
                              sets: current.sets.map((item, index) => index === setIndex ? { ...item, weightUnit: event.target.value as WeightUnit } : item),
                            }))}>
                              <option value="kg">kg</option><option value="lb">lb</option>
                            </select>
                          </div>
                        </label>
                        {exercise.sets.length > 1 && (
                          <button className="habit-action delete-action" type="button" aria-label={`Remove set ${setIndex + 1}`} onClick={() => updateExercise(exerciseIndex, (current) => ({
                            ...current, sets: current.sets.filter((_, index) => index !== setIndex),
                          }))}>Remove set</button>
                        )}
                      </div>
                    ))}
                  </div>
                  <button className="text-button health-add-set" type="button" onClick={() => updateExercise(exerciseIndex, (current) => ({
                    ...current, sets: [...current.sets, { reps: 8, weight: 0, weightUnit: current.sets.at(-1)?.weightUnit ?? 'kg' }],
                  }))}>＋ Add set</button>
                </div>
              ))}
              <button className="text-button" type="button" onClick={() => setWorkoutDraft({
                ...workoutDraft, exercises: [...workoutDraft.exercises, initialExercise()],
              })}>＋ Add exercise</button>
            </div>
            <div className="task-form-actions"><button className="primary-button" type="submit" disabled={saving}>{saving ? 'Saving…' : 'Save workout'}</button></div>
          </form>
          {loading ? <p className="task-empty">Loading workouts…</p> : workouts.length ? (
            <div className="health-entry-list">
              {workouts.map((workout) => (
                <article className="health-entry health-workout-entry" key={workout.id}>
                  <div className="health-entry-main">
                    <strong>{dateLabel(workout.date)}</strong>
                    <div className="health-workout-exercise-list">
                      {workout.exercises.map((exercise, index) => (
                        <div key={`${workout.id}-${index}`}>
                          <b>{exercise.name}</b>
                          <span>{exercise.sets.map((set) => `${set.reps} × ${set.weight} ${set.weightUnit}`).join(' · ')}</span>
                        </div>
                      ))}
                    </div>
                    {workout.notes && <p>{workout.notes}</p>}
                  </div>
                  <button className="habit-action delete-action" type="button" disabled={saving} onClick={() => confirmDelete('this workout', `${healthAPI}/workouts/${workout.id}`)}>Delete</button>
                </article>
              ))}
            </div>
          ) : <p className="task-empty">{error ? 'Workouts could not be loaded.' : 'No workouts logged yet.'}</p>}
        </>
      )}

      {tab === 'bodyweight' && (
        <>
          <form className="health-form" onSubmit={(event) => void saveBodyweight(event)}>
            <label className="task-field"><span>Date</span>
              <input type="date" required value={bodyweightDraft.date} onChange={(event) => setBodyweightDraft({ ...bodyweightDraft, date: event.target.value })} />
            </label>
            <label className="task-field"><span>Weight</span>
              <div className="health-input-unit">
                <input type="number" min="0.01" max="1000" step="0.01" required value={bodyweightDraft.weight} onChange={(event) => setBodyweightDraft({ ...bodyweightDraft, weight: event.target.value })} />
                <select aria-label="Bodyweight unit" value={bodyweightDraft.weightUnit} onChange={(event) => setBodyweightDraft({ ...bodyweightDraft, weightUnit: event.target.value as WeightUnit })}>
                  <option value="kg">kg</option><option value="lb">lb</option>
                </select>
              </div>
            </label>
            <label className="task-field health-wide-field"><span>Notes <small>Optional</small></span>
              <input maxLength={1000} value={bodyweightDraft.notes} onChange={(event) => setBodyweightDraft({ ...bodyweightDraft, notes: event.target.value })} />
            </label>
            <div className="task-form-actions"><button className="primary-button" type="submit" disabled={saving}>{saving ? 'Saving…' : 'Log weight'}</button></div>
          </form>
          {loading ? <p className="task-empty">Loading measurements…</p> : bodyweight.length ? (
            <div className="health-entry-list">
              {bodyweight.map((entry) => (
                <article className="health-entry" key={entry.id}>
                  <div className="health-entry-main"><strong>{entry.weight} {entry.weightUnit}</strong><span>{dateLabel(entry.date)}</span>{entry.notes && <p>{entry.notes}</p>}</div>
                  <button className="habit-action delete-action" type="button" disabled={saving} onClick={() => confirmDelete('this measurement', `${healthAPI}/bodyweight/${entry.id}`)}>Delete</button>
                </article>
              ))}
            </div>
          ) : <p className="task-empty">{error ? 'Measurements could not be loaded.' : 'No bodyweight entries yet.'}</p>}
        </>
      )}

      {tab === 'prs' && (
        <>
          <form className="health-form" onSubmit={(event) => void saveRecord(event)}>
            <label className="task-field"><span>Record</span>
              <input maxLength={100} required value={recordDraft.name} placeholder="e.g. 5K time, deadlift" onChange={(event) => setRecordDraft({ ...recordDraft, name: event.target.value })} />
            </label>
            <label className="task-field"><span>Value</span>
              <div className="health-input-unit">
                <input type="number" min="0.01" max="100000" step="0.01" required value={recordDraft.value} onChange={(event) => setRecordDraft({ ...recordDraft, value: event.target.value })} />
                <select aria-label="Record unit" value={recordDraft.unit} onChange={(event) => setRecordDraft({ ...recordDraft, unit: event.target.value })}>
                  <option value="kg">kg</option><option value="lb">lb</option><option value="km">km</option><option value="mi">mi</option><option value="min">min</option>
                </select>
              </div>
            </label>
            <label className="task-field"><span>Achieved</span>
              <input type="date" required value={recordDraft.date} onChange={(event) => setRecordDraft({ ...recordDraft, date: event.target.value })} />
            </label>
            <label className="task-field health-wide-field"><span>Notes <small>Optional</small></span>
              <input maxLength={1000} value={recordDraft.notes} onChange={(event) => setRecordDraft({ ...recordDraft, notes: event.target.value })} />
            </label>
            <div className="task-form-actions"><button className="primary-button" type="submit" disabled={saving}>{saving ? 'Saving…' : 'Save PR'}</button></div>
          </form>
          {loading ? <p className="task-empty">Loading records…</p> : records.length ? (
            <div className="health-entry-list">
              {records.map((record) => (
                <article className="health-entry" key={record.id}>
                  <div className="health-entry-main"><strong>{record.name}</strong><span>{record.value} {record.unit}</span><span>{dateLabel(record.date)}</span><span className="health-kind-tag">{record.automatic ? 'Best logged lift' : 'Manual record'}</span>{record.notes && <p>{record.notes}</p>}</div>
                  {!record.automatic && <button className="habit-action delete-action" type="button" disabled={saving} onClick={() => confirmDelete('this personal record', `${healthAPI}/prs/${record.id}`)}>Delete</button>}
                </article>
              ))}
            </div>
          ) : <p className="task-empty">{error ? 'Records could not be loaded.' : 'No personal records yet. Logged top weights appear here automatically.'}</p>}
        </>
      )}

      {tab === 'goals' && (
        <>
          <form className="health-form" onSubmit={(event) => void saveGoal(event)}>
            <label className="task-field health-wide-field"><span>Goal</span>
              <input maxLength={200} required value={goalDraft.title} placeholder="e.g. Run a half marathon" onChange={(event) => setGoalDraft({ ...goalDraft, title: event.target.value })} />
            </label>
            <label className="task-field"><span>Type</span>
              <select value={goalDraft.goalType} onChange={(event) => changeGoalType(event.target.value as GoalType)}>
                <option value="run_distance">Run distance</option><option value="run_duration">Run duration</option>
                <option value="lift_weight">Lifting weight</option><option value="bodyweight">Bodyweight</option>
              </select>
            </label>
            <label className="task-field"><span>Target</span>
              <div className="health-input-unit">
                <input type="number" min="0.01" max="100000" step="0.01" required value={goalDraft.targetValue} onChange={(event) => setGoalDraft({ ...goalDraft, targetValue: event.target.value })} />
                <select aria-label="Goal unit" value={goalDraft.unit} onChange={(event) => setGoalDraft({ ...goalDraft, unit: event.target.value })}>
                  {unitOptions(goalDraft.goalType).map((unit) => <option key={unit} value={unit}>{unit}</option>)}
                </select>
              </div>
            </label>
            <label className="task-field"><span>Target date <small>Optional</small></span>
              <input type="date" value={goalDraft.targetDate} onChange={(event) => setGoalDraft({ ...goalDraft, targetDate: event.target.value })} />
            </label>
            <label className="task-field health-wide-field"><span>Notes <small>Optional</small></span>
              <input maxLength={1000} value={goalDraft.notes} onChange={(event) => setGoalDraft({ ...goalDraft, notes: event.target.value })} />
            </label>
            <div className="task-form-actions"><button className="primary-button" type="submit" disabled={saving}>{saving ? 'Saving…' : 'Save goal'}</button></div>
          </form>
          {loading ? <p className="task-empty">Loading goals…</p> : goals.length ? (
            <div className="health-entry-list">
              {goals.map((goal) => (
                <article className={`health-entry ${goal.completed ? 'is-completed' : ''}`} key={goal.id}>
                  <div className="health-entry-main">
                    <strong>{goal.title}</strong><span>Target: {goal.targetValue} {goal.unit}</span>
                    <span>{goal.targetDate ? `By ${dateLabel(goal.targetDate)}` : 'No target date'}</span>
                    <span className="health-kind-tag">{goal.goalType.replace('_', ' ')}</span>
                    {goal.notes && <p>{goal.notes}</p>}
                  </div>
                  <div className="habit-actions">
                    <button className="habit-action" type="button" disabled={saving} onClick={() => void save<Goal>(`${healthAPI}/goals/${goal.id}`, 'PUT', { ...goal, completed: !goal.completed })}>
                      {goal.completed ? 'Reopen' : 'Complete'}
                    </button>
                    <button className="habit-action delete-action" type="button" disabled={saving} onClick={() => confirmDelete('this goal', `${healthAPI}/goals/${goal.id}`)}>Delete</button>
                  </div>
                </article>
              ))}
            </div>
          ) : <p className="task-empty">{error ? 'Goals could not be loaded.' : 'No goals saved yet.'}</p>}
        </>
      )}
    </section>
  )
}

export default HealthTracker
