ALTER TABLE tasks ADD COLUMN IF NOT EXISTS recurrence TEXT;
ALTER TABLE tasks ADD COLUMN IF NOT EXISTS recurrence_anchor_day SMALLINT;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'tasks_recurrence_schedule_check'
          AND conrelid = 'tasks'::regclass
    ) THEN
        ALTER TABLE tasks
            ADD CONSTRAINT tasks_recurrence_schedule_check
            CHECK (
                (recurrence IS NULL AND recurrence_anchor_day IS NULL)
                OR (
                    recurrence IN ('daily', 'weekly', 'monthly')
                    AND due_date IS NOT NULL
                    AND recurrence_anchor_day BETWEEN 1 AND 31
                )
            );
    END IF;
END $$;
