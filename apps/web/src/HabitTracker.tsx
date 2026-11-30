import { useEffect, useState } from 'react'

export type Habit = {
  id: string
  name: string
  description: string
  priority: 'low' | 'medium' | 'high'
  weeklyGoal: number
  createdAt: string
  updatedAt: string
  completionDays: string[]
}

type HabitInput = Pick<Habit, 'name' | 'description' | 'priority' | 'weeklyGoal'>

export type HabitSummary = {
  count: number
  completed: number
  goal: number
}

export type HabitLoadStatus = 'loading' | 'ready' | 'error'

type HabitTrackerProps = {
  onSummaryChange: (summary: HabitSummary) => void
  onHabitsChange: (habits: Habit[] | null, status: HabitLoadStatus) => void
}

const emptyDraft: HabitInput = {
  name: '',
  description: '',
  priority: 'medium',
  weeklyGoal: 3,
}

function localDate(date = new Date()) {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

function shiftDate(value: string, days: number) {
  const [year, month, day] = value.split('-').map(Number)
  const date = new Date(year, month - 1, day + days, 12)
  return localDate(date)
}

function weekStart(value: string) {
  const [year, month, day] = value.split('-').map(Number)
  const date = new Date(year, month - 1, day, 12)
  const mondayOffset = (date.getDay() + 6) % 7
  return shiftDate(value, -mondayOffset)
}

function weekDays(value: string) {
  const start = weekStart(value)
  return Array.from({ length: 7 }, (_, index) => shiftDate(start, index))
}

function prettyDate(value: string) {
  const [year, month, day] = value.split('-').map(Number)
  return new Intl.DateTimeFormat('en-US', { weekday: 'short' }).format(new Date(year, month - 1, day, 12))
}

function shortDate(value: string) {
  const [year, month, day] = value.split('-').map(Number)
  return new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric' }).format(new Date(year, month - 1, day, 12))
}

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const response = await fetch(url, init)
  if (!response.ok) {
    let message = `Request failed (${response.status})`
    try {
      const body: { error?: string } = await response.json()
      if (body.error) message = body.error
    } catch {
      // Keep the HTTP status message when the server does not return JSON.
    }
    throw new Error(message)
  }
  if (response.status === 204) return undefined as T
  return response.json() as Promise<T>
}

function HabitTracker({ onSummaryChange, onHabitsChange }: HabitTrackerProps) {
  const today = localDate()
  const [habits, setHabits] = useState<Habit[]>([])
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [draft, setDraft] = useState<HabitInput | null>(null)
  const [editingId, setEditingId] = useState<string | null>(null)
  const [expandedHabitIds, setExpandedHabitIds] = useState<Set<string>>(() => new Set())

  async function loadHabits() {
    setLoading(true)
    setError('')
    onHabitsChange(null, 'loading')
    try {
      const from = shiftDate(weekStart(today), -84)
      const params = new URLSearchParams({ from, to: today })
      const result = await request<Habit[]>(`/api/v1/habits?${params}`)
      setHabits(result)
      onHabitsChange(result, 'ready')
      const start = weekStart(today)
      const completed = result.reduce(
        (total, habit) => total + habit.completionDays.filter((date) => date >= start && date <= today).length,
        0,
      )
      const goal = result.reduce((total, habit) => total + habit.weeklyGoal, 0)
      onSummaryChange({ count: result.length, completed, goal })
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : 'Could not load habits')
      onHabitsChange(null, 'error')
      onSummaryChange({ count: 0, completed: 0, goal: 0 })
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void loadHabits()
  }, [])

  function openCreateForm() {
    setEditingId(null)
    setDraft({ ...emptyDraft })
    setError('')
  }

  function openEditForm(habit: Habit) {
    setEditingId(habit.id)
    setDraft({
      name: habit.name,
      description: habit.description,
      priority: habit.priority,
      weeklyGoal: habit.weeklyGoal,
    })
    setError('')
  }

  function toggleHabitDetails(id: string) {
    setExpandedHabitIds((current) => {
      const next = new Set(current)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  }

  async function saveHabit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!draft) return
    setSaving(true)
    setError('')
    try {
      await request<Habit>(
        editingId ? `/api/v1/habits/${editingId}` : '/api/v1/habits',
        {
          method: editingId ? 'PUT' : 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(draft),
        },
      )
      setDraft(null)
      setEditingId(null)
      await loadHabits()
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : 'Could not save habit')
    } finally {
      setSaving(false)
    }
  }

  async function deleteHabit(habit: Habit) {
    if (!window.confirm(`Delete "${habit.name}" and its completion history?`)) return
    setSaving(true)
    setError('')
    try {
      await request<void>(`/api/v1/habits/${habit.id}`, { method: 'DELETE' })
      if (editingId === habit.id) {
        setDraft(null)
        setEditingId(null)
      }
      await loadHabits()
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : 'Could not delete habit')
    } finally {
      setSaving(false)
    }
  }

  async function toggleCompletion(habit: Habit, date: string) {
    setSaving(true)
    setError('')
    const completed = habit.completionDays.includes(date)
    try {
      await request<void>(`/api/v1/habits/${habit.id}/completions/${date}`, {
        method: completed ? 'DELETE' : 'PUT',
      })
      await loadHabits()
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : 'Could not update completion')
    } finally {
      setSaving(false)
    }
  }

  return (
    <article className="panel habit-panel" id="tasks">
      <div className="panel-header">
        <div><div className="eyebrow">SMALL STEPS, OFTEN</div><h2>Habit tracker</h2></div>
        <button className="text-button" type="button" onClick={openCreateForm}>＋ Add habit</button>
      </div>

      {draft && (
        <form className="habit-form" onSubmit={(event) => void saveHabit(event)}>
          <label className="habit-field">
            <span>Habit name</span>
            <input
              autoFocus
              maxLength={100}
              required
              value={draft.name}
              onChange={(event) => setDraft({ ...draft, name: event.target.value })}
              placeholder="e.g. Morning walk"
            />
          </label>
          <label className="habit-field">
            <span>Weekly goal</span>
            <select
              value={draft.weeklyGoal}
              onChange={(event) => setDraft({ ...draft, weeklyGoal: Number(event.target.value) })}
            >
              {Array.from({ length: 7 }, (_, index) => index + 1).map((count) => (
                <option key={count} value={count}>{count} {count === 1 ? 'time' : 'times'} per week</option>
              ))}
            </select>
          </label>
          <label className="habit-field">
            <span>Priority</span>
            <select
              value={draft.priority}
              onChange={(event) => setDraft({ ...draft, priority: event.target.value as HabitInput['priority'] })}
            >
              <option value="high">High</option>
              <option value="medium">Medium</option>
              <option value="low">Low</option>
            </select>
          </label>
          <label className="habit-field habit-description-field">
            <span>Description <small>optional</small></span>
            <input
              maxLength={500}
              value={draft.description}
              onChange={(event) => setDraft({ ...draft, description: event.target.value })}
              placeholder="A note about this habit"
            />
          </label>
          <div className="habit-form-actions">
            <button className="primary-button" type="submit" disabled={saving}>{editingId ? 'Save changes' : 'Create habit'}</button>
            <button className="habit-cancel" type="button" onClick={() => setDraft(null)}>Cancel</button>
          </div>
        </form>
      )}

      {error && <p className="habit-error" role="alert">{error}</p>}
      {loading ? (
        <p className="habit-empty" role="status">Loading habits…</p>
      ) : habits.length === 0 ? (
        <p className="habit-empty">No habits yet. Add one to start building consistency.</p>
      ) : (
        <div className="habit-list">
          {habits.map((habit) => {
            const isExpanded = expandedHabitIds.has(habit.id)
            const isCompleteToday = habit.completionDays.includes(today)
            const completedThisWeek = habit.completionDays.filter((date) => date >= weekStart(today) && date <= today).length
            const completionPercent = Math.min(100, Math.round((completedThisWeek / habit.weeklyGoal) * 100))
            const trendWeeks = [3, 2, 1, 0].map((weeksAgo) => {
              const start = shiftDate(weekStart(today), -7 * weeksAgo)
              const end = shiftDate(start, 6)
              const count = habit.completionDays.filter((date) => date >= start && date <= end && date <= today).length
              return { start, count, percent: Math.min(100, Math.round((count / habit.weeklyGoal) * 100)) }
            })

            return (
              <section className={`habit-card ${isExpanded ? 'is-expanded' : ''}`} key={habit.id} aria-label={`${habit.name} habit`}>
                <div className="habit-summary-row">
                  <button
                    className="habit-title-toggle"
                    type="button"
                    aria-expanded={isExpanded}
                    aria-controls={isExpanded ? `habit-details-${habit.id}` : undefined}
                    onClick={() => toggleHabitDetails(habit.id)}
                  >
                    <span>{habit.name}</span>
                    <i aria-hidden="true">{isExpanded ? '⌃' : '⌄'}</i>
                  </button>
                  <button
                    className={`habit-today-toggle ${isCompleteToday ? 'is-complete' : ''}`}
                    type="button"
                    disabled={saving}
                    aria-pressed={isCompleteToday}
                    aria-label={isCompleteToday ? `Mark ${habit.name} incomplete today` : `Mark ${habit.name} complete today`}
                    onClick={() => void toggleCompletion(habit, today)}
                  >
                    <i aria-hidden="true">{isCompleteToday ? '✓' : '+'}</i>
                    <span>{isCompleteToday ? 'Done today' : 'Mark today'}</span>
                  </button>
                </div>

                {isExpanded && (
                  <div className="habit-expanded" id={`habit-details-${habit.id}`}>
                    <div className="habit-card-heading">
                      <span className={`priority-badge priority-${habit.priority}`}>{habit.priority} priority</span>
                      <div className="habit-actions">
                        <button className="habit-action" type="button" onClick={() => openEditForm(habit)}>Edit</button>
                        <button className="habit-action delete-action" type="button" disabled={saving} onClick={() => void deleteHabit(habit)}>Delete</button>
                      </div>
                    </div>
                    {habit.description && <p className="habit-description">{habit.description}</p>}

                    <div className="habit-progress-heading">
                      <span>This week <strong>{completedThisWeek} / {habit.weeklyGoal}</strong></span>
                      <strong>{completionPercent}%</strong>
                    </div>
                    <div className="habit-progress" aria-label={`${completionPercent}% of weekly goal`}>
                      <span style={{ width: `${completionPercent}%` }} />
                    </div>

                    <div className="habit-week" aria-label="Daily check-ins this week">
                      {weekDays(today).map((date) => {
                        const isComplete = habit.completionDays.includes(date)
                        const isFuture = date > today
                        return (
                          <button
                            className={`habit-day ${isComplete ? 'is-complete' : ''}`}
                            key={date}
                            type="button"
                            disabled={saving || isFuture}
                            aria-pressed={isComplete}
                            aria-label={`${prettyDate(date)} ${date}, ${isComplete ? 'completed' : isFuture ? 'upcoming' : 'not completed'}`}
                            onClick={() => void toggleCompletion(habit, date)}
                          >
                            <span>{prettyDate(date)}</span>
                            <i>{isComplete ? '✓' : ''}</i>
                          </button>
                        )
                      })}
                    </div>

                    <div className="habit-trend">
                      <div className="habit-trend-title">Last four weeks</div>
                      <div className="habit-trend-weeks">
                        {trendWeeks.map((week, index) => (
                          <div className="habit-trend-week" key={week.start}>
                            <div className="habit-trend-track" role="img" aria-label={`${week.percent}% of weekly goal, ${week.count} completions`}>
                              <span style={{ height: `${week.percent}%` }} />
                            </div>
                            <small>{index === 3 ? 'Now' : shortDate(week.start)}</small>
                            <strong>{week.percent}%</strong>
                          </div>
                        ))}
                        <div className="habit-trend-key">{habit.weeklyGoal} / wk goal</div>
                      </div>
                    </div>
                  </div>
                )}
              </section>
            )
          })}
        </div>
      )}
    </article>
  )
}

type HabitWeeklySummaryProps = {
  habits: Habit[] | null
  status: HabitLoadStatus
}

function formatWeekRange(start: string) {
  const end = shiftDate(start, 6)
  const [startYear, startMonth, startDay] = start.split('-').map(Number)
  const [endYear, endMonth, endDay] = end.split('-').map(Number)
  const startLabel = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric' })
    .format(new Date(startYear, startMonth - 1, startDay, 12))
  const endLabel = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', year: 'numeric' })
    .format(new Date(endYear, endMonth - 1, endDay, 12))
  return `${startLabel} – ${endLabel}`
}

export function HabitWeeklySummary({ habits, status }: HabitWeeklySummaryProps) {
  const today = localDate()
  const currentWeekStart = weekStart(today)
  const oldestWeekStart = shiftDate(currentWeekStart, -84)
  const [selectedWeekStart, setSelectedWeekStart] = useState(currentWeekStart)
  const selectedWeekEnd = shiftDate(selectedWeekStart, 6)
  const weekHabits = (habits ?? []).filter((habit) => habit.createdAt.slice(0, 10) <= selectedWeekEnd)
  const weekDaysForView = weekDays(selectedWeekStart)
  const habitCounts = weekHabits.map((habit) => ({
    habit,
    count: habit.completionDays.filter((date) => date >= selectedWeekStart && date <= selectedWeekEnd && date <= today).length,
  }))
  const totalCompletions = habitCounts.reduce((total, item) => total + item.count, 0)
  const totalGoal = weekHabits.reduce((total, { weeklyGoal }) => total + weeklyGoal, 0)
  const goalsMet = habitCounts.filter(({ habit, count }) => count >= habit.weeklyGoal).length
  const completionRate = totalGoal > 0 ? Math.min(100, Math.round((totalCompletions / totalGoal) * 100)) : 0
  const dailyCounts = weekDaysForView.map((date) => ({
    date,
    count: habitCounts.reduce(
      (total, { habit }) => total + Number(habit.completionDays.includes(date)),
      0,
    ),
  }))
  const maxDailyCount = Math.max(1, ...dailyCounts.map(({ count }) => count))

  function shiftWeek(amount: number) {
    setSelectedWeekStart((current) => shiftDate(current, amount * 7))
  }

  return (
    <article className="panel activity-panel habit-weekly-panel" id="learning">
      <div className="panel-header">
        <div><div className="eyebrow">YOUR HABITS</div><h2>Weekly activity</h2></div>
        <div className="week-navigation">
          <button type="button" aria-label="Previous week" disabled={selectedWeekStart <= oldestWeekStart} onClick={() => shiftWeek(-1)}>‹</button>
          <span>{formatWeekRange(selectedWeekStart)}</span>
          <button type="button" aria-label="Next week" disabled={selectedWeekStart >= currentWeekStart} onClick={() => shiftWeek(1)}>›</button>
        </div>
      </div>

      {status === 'loading' ? (
        <p className="habit-empty" role="status">Loading weekly habit data…</p>
      ) : status === 'error' ? (
        <p className="habit-error" role="alert">Weekly habit data is unavailable. See the tracker for details.</p>
      ) : weekHabits.length === 0 ? (
        <p className="habit-empty">No habits were active this week.</p>
      ) : (
        <>
          <div className="weekly-habit-stats">
            <div><span>CHECK-INS</span><strong>{totalCompletions}</strong><small>of {totalGoal} weekly target</small></div>
            <div><span>GOALS MET</span><strong>{goalsMet} / {weekHabits.length}</strong><small>habits at target</small></div>
            <div><span>COMPLETION</span><strong>{completionRate}%</strong><small>of weekly targets</small></div>
          </div>

          <div className="weekly-day-chart" aria-label="Habit completions by day">
            {dailyCounts.map(({ date, count }) => {
              const isFuture = date > today
              const [year, month, day] = date.split('-').map(Number)
              const dayNumber = new Intl.DateTimeFormat('en-US', { day: 'numeric' })
                .format(new Date(year, month - 1, day, 12))
              return (
                <div className={`weekly-day-column ${isFuture ? 'is-future' : ''}`} key={date}>
                  <strong>{isFuture ? '—' : count}</strong>
                  <div className="weekly-day-track" role="img" aria-label={`${prettyDate(date)} ${date}: ${isFuture ? 'upcoming' : `${count} completions`}`}>
                    <span style={{ height: isFuture ? '0%' : `${Math.round((count / maxDailyCount) * 100)}%` }} />
                  </div>
                  <small>{prettyDate(date)}</small>
                  <small>{dayNumber}</small>
                </div>
              )
            })}
          </div>

          <div className="weekly-habit-list">
            {habitCounts.map(({ habit, count }) => {
              const percent = Math.min(100, Math.round((count / habit.weeklyGoal) * 100))
              return (
                <div className="weekly-habit-row" key={habit.id}>
                  <span>{habit.name}<small>{habit.priority} priority</small></span>
                  <div className="weekly-habit-progress"><i style={{ width: `${percent}%` }} /></div>
                  <strong>{count} / {habit.weeklyGoal}</strong>
                </div>
              )
            })}
          </div>
        </>
      )}
    </article>
  )
}

export default HabitTracker
