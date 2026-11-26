import { useEffect, useState } from 'react'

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

const focusItems = [
  { title: 'Build the dashboard', category: 'PROJECT', time: '45 min', done: false },
  { title: 'Read 20 pages', category: 'LEARNING', time: '20 min', done: false },
  { title: 'Morning walk', category: 'HEALTH', time: '30 min', done: true },
]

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

function App() {
  const [weather, setWeather] = useState<WeatherData | null>(null)
  const [weatherError, setWeatherError] = useState(false)
  const [scoreboard, setScoreboard] = useState<Scoreboard | null>(null)
  const [scoresError, setScoresError] = useState(false)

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

  return (
    <main className="shell">
      <aside className="sidebar">
        <a className="brand" href="#home" aria-label="Dashboard home">
          <span className="brand-mark">D</span>
          <span>JC dashboard<span className="brand-dot">.</span></span>
        </a>
        <div className="side-label">WORKSPACE</div>
        <nav aria-label="Main navigation">
          <a className="nav-item active" href="#overview"><span>◫</span> Overview</a>
          <a className="nav-item" href="#tasks"><span>☷</span> Tasks & habits</a>
          <a className="nav-item" href="#learning"><span>⌘</span> Learning</a>
          <a className="nav-item" href="#finance"><span>↗</span> Finance</a>
        </nav>
        <div className="sidebar-bottom">
          <div className="avatar">JC</div>
          <div><strong>Jean</strong><small>Personal space</small></div>
          <span className="more">···</span>
        </div>
      </aside>

      <section className="content" id="overview">
        <header className="topbar">
          <div className="breadcrumb">Workspace <span>/</span> Overview</div>
          <div className="top-actions"><span className="sync"><i /> All systems operational</span><button className="icon-button" aria-label="Notifications">♧</button></div>
        </header>

        <div className="page">
          <div className="welcome-row">
            <div>
              <div className="eyebrow">{today.toUpperCase()}</div>
              <h1>Good morning, Jean <span>✳</span></h1>
              <p className="subtitle">A little progress, consistently, adds up to a lot.</p>
            </div>
            <button className="primary-button">＋ <span>Quick capture</span></button>
          </div>

          <section className="stats-grid" aria-label="Daily summary">
            <article className="stat-card"><div className="stat-heading">TASKS COMPLETED <span className="stat-icon lavender">✓</span></div><div className="stat-value">4<span className="stat-total"> / 6</span></div><div className="progress"><span style={{ width: '66%' }} /></div><div className="stat-foot">Two more to reach your daily goal</div></article>
            <article className="stat-card"><div className="stat-heading">HABIT STREAK <span className="stat-icon peach">✳</span></div><div className="stat-value">12 <span className="stat-unit">days</span></div><div className="stat-foot"><span className="positive">↑ 3 days</span> from last month</div></article>
            <article className="stat-card"><div className="stat-heading">LEARNING TIME <span className="stat-icon blue">◷</span></div><div className="stat-value">3.5 <span className="stat-unit">hrs</span></div><div className="stat-foot">This week <span className="muted">·</span> <span className="positive">On track</span></div></article>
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

          <section className="lower-grid">
            <article className="panel focus-panel" id="tasks">
              <div className="panel-header"><div><div className="eyebrow">YOUR DAY</div><h2>Today's focus</h2></div><button className="text-button">View all <span>→</span></button></div>
              <div className="focus-list">{focusItems.map((item) => <label className={`focus-item ${item.done ? 'is-done' : ''}`} key={item.title}><input type="checkbox" defaultChecked={item.done} /><span className="task-copy"><strong>{item.title}</strong><small>{item.category}</small></span><span className="task-time">{item.time}</span></label>)}</div>
              <button className="add-task">＋ Add a task</button>
            </article>

            <article className="panel activity-panel" id="learning">
              <div className="panel-header"><div><div className="eyebrow">YOUR MOMENTUM</div><h2>Weekly activity</h2></div><button className="select-button">This week⌄</button></div>
              <div className="chart" role="img" aria-label="Weekly activity chart showing steady progress through the week"><div className="chart-y"><span>8h</span><span>6h</span><span>4h</span><span>2h</span><span>0h</span></div><div className="chart-area"><div className="chart-lines"><i /><i /><i /><i /><i /></div><svg viewBox="0 0 500 145" preserveAspectRatio="none" aria-hidden="true"><defs><linearGradient id="fill" x1="0" x2="0" y1="0" y2="1"><stop offset="0%" stopColor="#8b7cf6" stopOpacity=".22"/><stop offset="100%" stopColor="#8b7cf6" stopOpacity="0"/></linearGradient></defs><path d="M0 112 C35 98 48 109 83 86 S140 97 166 75 S217 88 250 62 S300 76 333 53 S389 72 415 38 S467 53 500 21 L500 145 L0 145Z" fill="url(#fill)"/><path d="M0 112 C35 98 48 109 83 86 S140 97 166 75 S217 88 250 62 S300 76 333 53 S389 72 415 38 S467 53 500 21" fill="none" stroke="#8273ed" strokeWidth="3" strokeLinecap="round"/></svg><div className="chart-x"><span>Mon</span><span>Tue</span><span>Wed</span><span>Thu</span><span>Fri</span><span>Sat</span><span>Sun</span></div></div></div>
              <div className="chart-legend"><span><i /> Focus time</span><strong>3h 25m <small>this week</small></strong></div>
            </article>
          </section>

          <section className="panel nhl-panel" aria-label="NHL scores">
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
                    <div className="nhl-team-row">
                      <span className="nhl-team-abbr">{game.awayTeam.abbreviation}</span>
                      <span className="nhl-team-name">{game.awayTeam.name}</span>
                      <strong>{game.awayTeam.score ?? '—'}</strong>
                    </div>
                    <div className="nhl-team-row">
                      <span className="nhl-team-abbr">{game.homeTeam.abbreviation}</span>
                      <span className="nhl-team-name">{game.homeTeam.name}</span>
                      <strong>{game.homeTeam.score ?? '—'}</strong>
                    </div>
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

          <footer className="page-footer"><span>PERSONAL DASHBOARD <b>·</b> DEVELOPMENT PREVIEW</span><span>Last updated just now</span></footer>
        </div>
      </section>
    </main>
  )
}

export default App
