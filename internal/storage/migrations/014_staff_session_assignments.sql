CREATE TABLE staff_session_assignments (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  school_session_id INTEGER NOT NULL REFERENCES master_data(id) ON DELETE RESTRICT,
  PRIMARY KEY(user_id, school_session_id)
);
CREATE INDEX staff_session_assignments_session ON staff_session_assignments(school_session_id, user_id);
