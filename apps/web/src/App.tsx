import { useEffect, useState } from 'react'
import HabitTracker, { HabitWeeklySummary, type Habit, type HabitLoadStatus, type HabitSummary } from './HabitTracker'
import TaskTracker from './TaskTracker'
import LibraryPage from './LibraryPage'
import HealthTracker from './HealthTracker'

type WeatherData = {
  location: string
  temperatureC: number
  apparentTemperatureC: number
  relativeHumidityPercent: number
  windSpeedKmh: number
  weatherCode: number
  isDay: boolean
  observedAt: string
}

type ScoreTeam = {
  name: string
  abbreviation: string
  score?: number
}

const favoriteTeamAbbreviation = 'MTL'

type NHLGame = {
  id: number
  startTimeUtc: string
  state: string
  period?: number
  periodType?: string
  timeRemaining?: string
  awayTeam: ScoreTeam
  homeTeam: ScoreTeam
}

type Scoreboard = {
  date: string
  isUpcoming: boolean
  games: NHLGame[]
}

const weatherDescriptions: Record<number, string> = {
  0: 'Clear sky',
  1: 'Mostly clear',
  2: 'Partly cloudy',
  3: 'Overcast',
  45: 'Foggy',
  48: 'Rime fog',
  51: 'Light drizzle',
  53: 'Drizzle',
  55: 'Heavy drizzle',
  56: 'Freezing drizzle',
  57: 'Freezing drizzle',
  61: 'Light rain',
  63: 'Rain',
  65: 'Heavy rain',
  66: 'Freezing rain',
  67: 'Freezing rain',
  71: 'Light snow',
  73: 'Snow',
  75: 'Heavy snow',
  77: 'Snow grains',
  80: 'Rain showers',
  81: 'Rain showers',
  82: 'Heavy rain showers',
  85: 'Snow showers',
  86: 'Heavy snow showers',
  95: 'Thunderstorm',
  96: 'Thunderstorm with hail',
  99: 'Thunderstorm with hail',
}

function weatherDescription(code: number) {
  return weatherDescriptions[code] ?? 'Current conditions'
}

function weatherIcon(code: number, isDay: boolean) {
  if (code === 0) return isDay ? '☀' : '☾'
  if ([1, 2, 3, 45, 48].includes(code)) return '☁'
  if ([71, 73, 75, 77, 85, 86].includes(code)) return '❄'
  if (code >= 95) return '⚡'
  return '☂'
}

function formatScoreboardDate(date: string) {
  return new Intl.DateTimeFormat('en-CA', {
    weekday: 'long',
    month: 'short',
    day: 'numeric',
  }).format(new Date(`${date}T12:00:00`))
}

function gameStatus(game: NHLGame) {
  if (game.state === 'LIVE' || game.state === 'CRIT') {
    const period = game.periodType && game.periodType !== 'REG'
      ? game.periodType
      : `P${game.period ?? ''}`
    return `Live · ${period} ${game.timeRemaining ?? ''}`.trim()
  }
  if (['OFF', 'FINAL', 'POST'].includes(game.state)) return 'Final'
  if (game.startTimeUtc) {
    const start = new Intl.DateTimeFormat('en-CA', {
      hour: 'numeric',
      minute: '2-digit',
      timeZone: 'America/Toronto',
      timeZoneName: 'short',
    }).format(new Date(game.startTimeUtc))
    return `Starts ${start}`
  }
  return game.state
}

function TeamRow({ team }: { team: ScoreTeam }) {
  const isFavorite = team.abbreviation === favoriteTeamAbbreviation
  return (
    <div className={`nhl-team-row ${isFavorite ? 'is-favorite' : ''}`}>
      <span className="nhl-team-abbr">{team.abbreviation}</span>
      <span className="nhl-team-name">{team.name}</span>
      {isFavorite && <span className="nhl-favorite-tag" title="Your favorite team">Favorite</span>}
      <strong>{team.score ?? '—'}</strong>
    </div>
  )
}

function App() {
  const [weather, setWeather] = useState<WeatherData | null>(null)
  const [weatherError, setWeatherError] = useState(false)
  const [scoreboard, setScoreboard] = useState<Scoreboard | null>(null)
  const [scoresError, setScoresError] = useState(false)
  const [habitSummary, setHabitSummary] = useState<HabitSummary | null>(null)
  const [taskCount, setTaskCount] = useState(0)
  const [habitData, setHabitData] = useState<{ habits: Habit[] | null; status: HabitLoadStatus }>({
    habits: null,
    status: 'loading',
  })

  useEffect(() => {
    let active = true

    const loadWeather = async () => {
      try {
        const response = await fetch('/api/v1/weather')
        if (!response.ok) throw new Error('Weather request failed')
        const data: WeatherData = await response.json()
        if (active) {
          setWeather(data)
          setWeatherError(false)
        }
      } catch {
        if (active) setWeatherError(true)
      }
    }

    void loadWeather()
    const intervalId = window.setInterval(() => void loadWeather(), 10 * 60 * 1000)

    return () => {
      active = false
      window.clearInterval(intervalId)
    }
  }, [])

  useEffect(() => {
    let active = true

    const loadScores = async () => {
      try {
        const response = await fetch('/nhl-api/api/v1/scores')
        if (!response.ok) throw new Error('NHL scores request failed')
        const data: Scoreboard = await response.json()
        if (active) {
          setScoreboard(data)
          setScoresError(false)
        }
      } catch {
        if (active) setScoresError(true)
      }
    }

    void loadScores()
    const intervalId = window.setInterval(() => void loadScores(), 60 * 1000)

    return () => {
      active = false
      window.clearInterval(intervalId)
    }
  }, [])

  const today = new Intl.DateTimeFormat('en-US', {
    weekday: 'long',
    month: 'long',
    day: 'numeric',
  }).format(new Date())
  const weatherStatus = weatherError
    ? weather
      ? `Refresh failed · last observed ${weather.observedAt.replace('T', ' ')}`
      : 'Weather unavailable'
    : weather
      ? `Humidity ${weather.relativeHumidityPercent}% · ${weather.observedAt.replace('T', ' ')}`
      : 'Loading'
  const habitPercent = habitSummary && habitSummary.goal > 0
    ? Math.min(100, Math.round((habitSummary.completed / habitSummary.goal) * 100))
    : null
  const habitStatusText = habitData.status === 'loading'
    ? 'Loading habit data'
    : habitData.status === 'error'
      ? 'Habit data unavailable'
      : habitSummary?.count
        ? `${habitSummary.completed} of ${habitSummary.goal} weekly completions`
        : 'Add a habit below to start tracking'
  const grafanaUrl = ['5173', '8088'].includes(window.location.port)
    ? `http://${window.location.hostname}:3000/d/dashboard-service-observability`
    : '/grafana/d/dashboard-service-observability'

  return (
    <main className="shell">
      <aside className="sidebar">
        <a className="brand" href="#overview" aria-label="Dashboard home">
          <span className="brand-mark">D</span>
          <span>JC dashboard<span className="brand-dot">.</span></span>
        </a>
        <div className="side-label">WORKSPACE</div>
        <nav aria-label="Main navigation">
          <a className="nav-item active" href="#overview"><span>◫</span> Overview</a>
          <a className="nav-item" href="#tasks"><span>☷</span> Tasks & habits</a>
          <a className="nav-item" href="#learning"><span>⌘</span> Weekly activity</a>
          <a className="nav-item" href="#library"><span>📚</span> Library</a>
          <a className="nav-item" href="#health"><span>♥</span> Health tracker</a>
          <a className="nav-item" href="#nhl"><span>◉</span> NHL scores</a>
        </nav>
      </aside>

      <section className="content" id="overview">
        <header className="topbar">
          <div className="breadcrumb">Workspace <span>/</span> Overview</div>
          <a className="grafana-link" href={grafanaUrl} target="_blank" rel="noreferrer">Grafana ↗</a>
        </header>

        <div className="page">
          <div className="welcome-row">
            <div>
              <div className="eyebrow">{today.toUpperCase()}</div>
              <h1>Good morning, Jean <span>✳</span></h1>
              <p className="subtitle">A little progress, consistently, adds up to a lot.</p>
            </div>
          </div>

          <section className="stats-grid" aria-label="Daily summary">
            <article className="stat-card"><div className="stat-heading">TASKS TRACKED <span className="stat-icon lavender">☷</span></div><div className="stat-value">{taskCount}</div><div className="stat-foot">Tasks in your list</div></article>
            <article className="stat-card"><div className="stat-heading">HABIT COMPLETION <span className="stat-icon peach">✳</span></div><div className="stat-value">{habitPercent === null ? '—' : `${habitPercent}%`}</div><div className="stat-foot">{habitStatusText}</div></article>
            <article className="stat-card weather-card" aria-label="Current Ottawa weather">
              <div className="stat-heading">WEATHER · {weather?.location.toUpperCase() ?? 'OTTAWA, ONTARIO'} <span className="weather-icon" aria-hidden="true">{weather ? weatherIcon(weather.weatherCode, weather.isDay) : '…'}</span></div>
              <div className="weather-temperature">{weather ? Math.round(weather.temperatureC) : '—'}<span>°C</span></div>
              <div className="weather-condition">{weather ? weatherDescription(weather.weatherCode) : weatherError ? 'Weather unavailable' : 'Loading weather…'}</div>
              {weather && <div className="weather-details">Feels like {Math.round(weather.apparentTemperatureC)}° · Wind {Math.round(weather.windSpeedKmh)} km/h</div>}
              <div className={`weather-foot ${weatherError ? 'weather-error' : ''}`}>
                <a href="https://open-meteo.com/" target="_blank" rel="noreferrer">Open-Meteo</a>
                <span> · {weatherStatus}</span>
              </div>
            </article>
          </section>

          <TaskTracker onTaskCountChange={setTaskCount} />

          <section className="lower-grid">
            <HabitTracker
              onSummaryChange={setHabitSummary}
              onHabitsChange={(loadedHabits, status) => setHabitData({ habits: loadedHabits, status })}
            />
            <HabitWeeklySummary habits={habitData.habits} status={habitData.status} />
          </section>

          <HealthTracker />

          <section className="panel nhl-panel" id="nhl" aria-label="NHL scores">
            <div className="panel-header">
              <div><div className="eyebrow">AROUND THE LEAGUE</div><h2>NHL scores</h2></div>
              <span className="nhl-date">{scoreboard ? `${scoreboard.isUpcoming ? 'Next games · ' : ''}${formatScoreboardDate(scoreboard.date)}` : 'Loading'}</span>
            </div>
            {scoreboard && scoreboard.games.length > 0 ? (
              <div className="nhl-games">
                {scoreboard.games.map((game) => (
                  <article className="nhl-game" key={game.id}>
                    <div className="nhl-game-status">
                      <span className={`nhl-status-dot ${game.state === 'LIVE' || game.state === 'CRIT' ? 'is-live' : ''}`} />
                      {gameStatus(game)}
                    </div>
                    <TeamRow team={game.awayTeam} />
                    <TeamRow team={game.homeTeam} />
                  </article>
                ))}
              </div>
            ) : (
              <p className={`nhl-empty ${scoresError ? 'weather-error' : ''}`}>
                {scoresError ? 'Scores unavailable' : scoreboard ? 'No games are scheduled.' : 'Loading scores…'}
              </p>
            )}
            <div className={`nhl-attribution ${scoresError ? 'weather-error' : ''}`}>
              <a href="https://www.nhl.com/scores" target="_blank" rel="noreferrer">NHL.com scores</a>
              <span>{scoresError ? ' · Refresh failed' : scoreboard ? ' · Updates every minute' : ''}</span>
            </div>
          </section>

          <LibraryPage />

        </div>
      </section>
    </main>
  )
}

export default App
