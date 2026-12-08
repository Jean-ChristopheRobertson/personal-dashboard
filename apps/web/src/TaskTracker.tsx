import { useEffect, useState, type FormEvent } from 'react'

type Importance = 'low' | 'medium' | 'high'
type Recurrence = 'daily' | 'weekly' | 'monthly'

type Task = {
  id: string
  title: string
  description: string
  dueDate: string | null
  importance: Importance
  importanceColor: string
  recurrence: Recurrence | null
  categoryId: string | null
  categoryName: string | null
  createdAt: string
  updatedAt: string
}

type TaskCategory = {
  id: string
  name: string
  createdAt: string
  updatedAt: string
}

type TaskDraft = {
  title: string
  description: string
  dueDate: string
  importance: Importance
  recurrence: Recurrence | ''
  categoryId: string
}

const emptyTaskDraft: TaskDraft = {
  title: '',
  description: '',
  dueDate: '',
  importance: 'medium',
  recurrence: '',
  categoryId: '',
}

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const response = await fetch(url, init)
  if (!response.ok) {
    let message = `Request failed (${response.status})`
    try {
      const body: { error?: string } = await response.json()
      if (body.error) message = body.error
    } catch {
      // Retain the HTTP status when the server does not return JSON.
    }
    throw new Error(message)
  }
  if (response.status === 204) return undefined as T
  return response.json() as Promise<T>
}

function formatDueDate(value: string) {
  const [year, month, day] = value.split('-').map(Number)
  return new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', year: 'numeric' })
    .format(new Date(year, month - 1, day, 12))
}

type TaskTrackerProps = {
  onTaskCountChange: (count: number) => void
}

function TaskTracker({ onTaskCountChange }: TaskTrackerProps) {
  const [tasks, setTasks] = useState<Task[]>([])
  const [categories, setCategories] = useState<TaskCategory[]>([])
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [successMessage, setSuccessMessage] = useState('')
  const [taskDraft, setTaskDraft] = useState<TaskDraft | null>(null)
  const [editingTaskId, setEditingTaskId] = useState<string | null>(null)
  const [categoryDraft, setCategoryDraft] = useState('')
  const [editingCategoryId, setEditingCategoryId] = useState<string | null>(null)
  const [showCategories, setShowCategories] = useState(false)

  async function loadTracker() {
    setLoading(true)
    setError('')
    try {
      const [loadedTasks, loadedCategories] = await Promise.all([
        request<Task[]>('/tasks-api/api/v1/tasks'),
        request<TaskCategory[]>('/tasks-api/api/v1/task-categories'),
      ])
      setTasks(loadedTasks)
      setCategories(loadedCategories)
      onTaskCountChange(loadedTasks.length)
    } catch (loadError) {
      setError(loadError instanceof Error ? loadError.message : 'Could not load tasks')
      onTaskCountChange(0)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void loadTracker()
  }, [])

  function openCreateTask() {
    setEditingTaskId(null)
    setTaskDraft({ ...emptyTaskDraft })
    setError('')
    setSuccessMessage('')
  }

  function openEditTask(task: Task) {
    setEditingTaskId(task.id)
    setTaskDraft({
      title: task.title,
      description: task.description,
      dueDate: task.dueDate ?? '',
      importance: task.importance,
      recurrence: task.recurrence ?? '',
      categoryId: task.categoryId ?? '',
    })
    setError('')
    setSuccessMessage('')
  }

  async function saveTask(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!taskDraft) return
    setSaving(true)
    setError('')
    setSuccessMessage('')
    try {
      const payload = {
        ...taskDraft,
        dueDate: taskDraft.dueDate || null,
        recurrence: taskDraft.recurrence || null,
        categoryId: taskDraft.categoryId || null,
      }
      await request<Task>(
        editingTaskId
          ? `/tasks-api/api/v1/tasks/${editingTaskId}`
          : '/tasks-api/api/v1/tasks',
        {
          method: editingTaskId ? 'PUT' : 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        },
      )
      setTaskDraft(null)
      setEditingTaskId(null)
      await loadTracker()
    } catch (saveError) {
      setError(saveError instanceof Error ? saveError.message : 'Could not save task')
    } finally {
      setSaving(false)
    }
  }

  async function deleteTask(task: Task) {
    if (!window.confirm(`Delete "${task.title}"?`)) return
    setSaving(true)
    setError('')
    setSuccessMessage('')
    try {
      await request<void>(`/tasks-api/api/v1/tasks/${task.id}`, { method: 'DELETE' })
      if (editingTaskId === task.id) {
        setTaskDraft(null)
        setEditingTaskId(null)
      }
      await loadTracker()
    } catch (deleteError) {
      setError(deleteError instanceof Error ? deleteError.message : 'Could not delete task')
    } finally {
      setSaving(false)
    }
  }

  async function completeTask(task: Task) {
    setSaving(true)
    setError('')
    setSuccessMessage('')
    try {
      const updated = await request<Task>(`/tasks-api/api/v1/tasks/${task.id}/complete`, { method: 'POST' })
      await loadTracker()
      if (updated.dueDate) {
        setSuccessMessage(`Next occurrence of "${task.title}" is due ${formatDueDate(updated.dueDate)}`)
      }
    } catch (completeError) {
      setError(completeError instanceof Error ? completeError.message : 'Could not complete recurring task')
    } finally {
      setSaving(false)
    }
  }

  async function saveCategory(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setSaving(true)
    setError('')
    setSuccessMessage('')
    try {
      await request<TaskCategory>(
        editingCategoryId
          ? `/tasks-api/api/v1/task-categories/${editingCategoryId}`
          : '/tasks-api/api/v1/task-categories',
        {
          method: editingCategoryId ? 'PUT' : 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ name: categoryDraft }),
        },
      )
      setCategoryDraft('')
      setEditingCategoryId(null)
      await loadTracker()
    } catch (saveError) {
      setError(saveError instanceof Error ? saveError.message : 'Could not save category')
    } finally {
      setSaving(false)
    }
  }

  async function deleteCategory(category: TaskCategory) {
    if (!window.confirm(`Delete the "${category.name}" category? Tasks will be kept.`)) return
    setSaving(true)
    setError('')
    setSuccessMessage('')
    try {
      await request<void>(`/tasks-api/api/v1/task-categories/${category.id}`, { method: 'DELETE' })
      if (editingCategoryId === category.id) {
        setCategoryDraft('')
        setEditingCategoryId(null)
      }
      await loadTracker()
    } catch (deleteError) {
      setError(deleteError instanceof Error ? deleteError.message : 'Could not delete category')
    } finally {
      setSaving(false)
    }
  }

  return (
    <section className="panel task-panel" id="tasks" aria-label="Task tracker">
      <div className="panel-header">
        <div>
          <div className="eyebrow">YOUR WORK</div>
          <h2>Tasks</h2>
        </div>
        <div className="task-panel-actions">
          <button
            className="text-button"
            type="button"
            onClick={() => {
              setShowCategories((visible) => !visible)
              setError('')
            }}
          >
            {showCategories ? 'Hide categories' : 'Manage categories'}
          </button>
          <button className="primary-button task-add-button" type="button" onClick={openCreateTask}>
            Add task <span>＋</span>
          </button>
        </div>
      </div>

      {taskDraft && (
        <form className="task-form" onSubmit={(event) => void saveTask(event)}>
          <label className="task-field">
            <span>Title</span>
            <input
              autoFocus
              maxLength={200}
              required
              value={taskDraft.title}
              onChange={(event) => setTaskDraft({ ...taskDraft, title: event.target.value })}
            />
          </label>
          <label className="task-field">
            <span>Due date <small>{taskDraft.recurrence ? 'Required for repeats' : 'Optional'}</small></span>
            <input
              type="date"
              required={!!taskDraft.recurrence}
              value={taskDraft.dueDate}
              onChange={(event) => setTaskDraft({ ...taskDraft, dueDate: event.target.value })}
            />
          </label>
          <label className="task-field">
            <span>Repeat</span>
            <select
              value={taskDraft.recurrence}
              onChange={(event) => setTaskDraft({
                ...taskDraft,
                recurrence: event.target.value as Recurrence | '',
              })}
            >
              <option value="">Never</option>
              <option value="daily">Daily</option>
              <option value="weekly">Weekly</option>
              <option value="monthly">Monthly</option>
            </select>
          </label>
          <label className="task-field">
            <span>Importance</span>
            <select
              value={taskDraft.importance}
              onChange={(event) => setTaskDraft({ ...taskDraft, importance: event.target.value as Importance })}
            >
              <option value="low">Low</option>
              <option value="medium">Medium</option>
              <option value="high">High</option>
            </select>
          </label>
          <label className="task-field">
            <span>Category <small>Optional</small></span>
            <select
              value={taskDraft.categoryId}
              onChange={(event) => setTaskDraft({ ...taskDraft, categoryId: event.target.value })}
            >
              <option value="">No category</option>
              {categories.map((category) => (
                <option key={category.id} value={category.id}>{category.name}</option>
              ))}
            </select>
          </label>
          <label className="task-field task-description-field">
            <span>Description <small>Optional</small></span>
            <textarea
              maxLength={1000}
              rows={2}
              value={taskDraft.description}
              onChange={(event) => setTaskDraft({ ...taskDraft, description: event.target.value })}
            />
          </label>
          <div className="task-form-actions">
            <button className="primary-button" type="submit" disabled={saving}>
              {saving ? 'Saving…' : editingTaskId ? 'Save changes' : 'Create task'}
            </button>
            <button className="habit-cancel" type="button" onClick={() => setTaskDraft(null)}>Cancel</button>
          </div>
        </form>
      )}

      {showCategories && (
        <div className="category-manager">
          <div className="category-manager-heading">
            <div>
              <strong>Task categories</strong>
              <span>Organize tasks with reusable labels.</span>
            </div>
          </div>
          <form className="category-form" onSubmit={(event) => void saveCategory(event)}>
            <label className="task-field">
              <span>{editingCategoryId ? 'Edit category' : 'New category'}</span>
              <input
                autoFocus
                maxLength={50}
                required
                value={categoryDraft}
                onChange={(event) => setCategoryDraft(event.target.value)}
              />
            </label>
            <div className="task-form-actions">
              <button className="primary-button" type="submit" disabled={saving}>
                {saving ? 'Saving…' : editingCategoryId ? 'Save category' : 'Add category'}
              </button>
              {editingCategoryId && (
                <button
                  className="habit-cancel"
                  type="button"
                  onClick={() => {
                    setCategoryDraft('')
                    setEditingCategoryId(null)
                  }}
                >
                  Cancel
                </button>
              )}
            </div>
          </form>
          {categories.length > 0 ? (
            <ul className="category-list">
              {categories.map((category) => (
                <li key={category.id}>
                  <span>{category.name}</span>
                  <div className="habit-actions">
                    <button
                      className="habit-action"
                      type="button"
                      disabled={saving}
                      onClick={() => {
                        setEditingCategoryId(category.id)
                        setCategoryDraft(category.name)
                      }}
                    >
                      Edit
                    </button>
                    <button
                      className="habit-action delete-action"
                      type="button"
                      disabled={saving}
                      onClick={() => void deleteCategory(category)}
                    >
                      Delete
                    </button>
                  </div>
                </li>
              ))}
            </ul>
          ) : (
            <p className="category-empty">No categories yet.</p>
          )}
        </div>
      )}

      {error && <p className="habit-error" role="alert">{error}</p>}
      {successMessage && <p className="task-success" role="status">{successMessage}</p>}
      {loading ? (
        <p className="task-empty">Loading tasks…</p>
      ) : tasks.length > 0 ? (
        <div className="task-list">
          {tasks.map((task) => (
            <article
              className="task-card"
              key={task.id}
              style={{ borderLeftColor: task.importanceColor }}
            >
              <div className="task-card-main">
                <div className="task-card-heading">
                  <h3>{task.title}</h3>
                  <span
                    className={`task-importance task-importance-${task.importance}`}
                    style={{ backgroundColor: `${task.importanceColor}1a` }}
                  >
                    {task.importance}
                  </span>
                </div>
                {task.description && <p className="task-description">{task.description}</p>}
                <div className="task-meta">
                  {task.dueDate && <span>Due {formatDueDate(task.dueDate)}</span>}
                  {task.recurrence && <span>Repeats {task.recurrence}</span>}
                  {task.categoryName && <span className="task-category-tag">{task.categoryName}</span>}
                  {!task.dueDate && !task.categoryName && !task.recurrence && <span>No due date or category</span>}
                </div>
              </div>
              <div className="habit-actions task-actions">
                {task.recurrence && (
                  <button
                    className="habit-action complete-action"
                    type="button"
                    disabled={saving}
                    title="Complete this occurrence and schedule the next one"
                    onClick={() => void completeTask(task)}
                  >
                    Complete
                  </button>
                )}
                <button className="habit-action" type="button" disabled={saving} onClick={() => openEditTask(task)}>
                  Edit
                </button>
                <button className="habit-action delete-action" type="button" disabled={saving} onClick={() => void deleteTask(task)}>
                  Delete
                </button>
              </div>
            </article>
          ))}
        </div>
      ) : (
        <p className="task-empty">{error ? 'Tasks could not be loaded.' : 'No tasks yet. Add one to get started.'}</p>
      )}
    </section>
  )
}

export default TaskTracker
