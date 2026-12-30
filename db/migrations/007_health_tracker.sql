CREATE TABLE IF NOT EXISTS health_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_date DATE NOT NULL,
    distance NUMERIC(9, 3) NOT NULL CHECK (distance > 0),
    distance_unit TEXT NOT NULL CHECK (distance_unit IN ('km', 'mi')),
    duration_seconds INT NOT NULL CHECK (duration_seconds > 0),
    route TEXT NOT NULL DEFAULT '' CHECK (length(route) <= 200),
    notes TEXT NOT NULL DEFAULT '' CHECK (length(notes) <= 2000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS health_runs_date_idx ON health_runs(run_date DESC);

CREATE TABLE IF NOT EXISTS health_workouts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workout_date DATE NOT NULL,
    notes TEXT NOT NULL DEFAULT '' CHECK (length(notes) <= 2000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS health_workouts_date_idx ON health_workouts(workout_date DESC);

CREATE TABLE IF NOT EXISTS health_workout_exercises (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workout_id UUID NOT NULL REFERENCES health_workouts(id) ON DELETE CASCADE,
    exercise_name TEXT NOT NULL CHECK (length(trim(exercise_name)) BETWEEN 1 AND 100),
    exercise_order INT NOT NULL CHECK (exercise_order > 0)
);

CREATE INDEX IF NOT EXISTS health_workout_exercises_workout_idx
    ON health_workout_exercises(workout_id, exercise_order);

CREATE TABLE IF NOT EXISTS health_workout_sets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    exercise_id UUID NOT NULL REFERENCES health_workout_exercises(id) ON DELETE CASCADE,
    set_order INT NOT NULL CHECK (set_order > 0),
    reps INT NOT NULL CHECK (reps > 0),
    weight NUMERIC(9, 3) NOT NULL CHECK (weight >= 0),
    weight_unit TEXT NOT NULL CHECK (weight_unit IN ('kg', 'lb'))
);

CREATE INDEX IF NOT EXISTS health_workout_sets_exercise_idx
    ON health_workout_sets(exercise_id, set_order);

CREATE TABLE IF NOT EXISTS health_bodyweight_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    measured_on DATE NOT NULL,
    weight NUMERIC(8, 3) NOT NULL CHECK (weight > 0),
    weight_unit TEXT NOT NULL CHECK (weight_unit IN ('kg', 'lb')),
    notes TEXT NOT NULL DEFAULT '' CHECK (length(notes) <= 1000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS health_bodyweight_date_idx
    ON health_bodyweight_entries(measured_on DESC);

CREATE TABLE IF NOT EXISTS health_personal_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 100),
    value NUMERIC(9, 3) NOT NULL CHECK (value > 0),
    unit TEXT NOT NULL CHECK (unit IN ('kg', 'lb', 'km', 'mi', 'min')),
    achieved_on DATE NOT NULL,
    notes TEXT NOT NULL DEFAULT '' CHECK (length(notes) <= 1000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS health_personal_records_date_idx
    ON health_personal_records(achieved_on DESC);

CREATE TABLE IF NOT EXISTS health_goals (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title TEXT NOT NULL CHECK (length(trim(title)) BETWEEN 1 AND 200),
    goal_type TEXT NOT NULL CHECK (goal_type IN ('run_distance', 'run_duration', 'lift_weight', 'bodyweight')),
    target_value NUMERIC(9, 3) NOT NULL CHECK (target_value > 0),
    unit TEXT NOT NULL CHECK (unit IN ('kg', 'lb', 'km', 'mi', 'min')),
    target_date DATE,
    notes TEXT NOT NULL DEFAULT '' CHECK (length(notes) <= 1000),
    completed BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS health_goals_created_idx ON health_goals(created_at DESC);
