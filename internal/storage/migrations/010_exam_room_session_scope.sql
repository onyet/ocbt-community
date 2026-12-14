CREATE TABLE exam_rooms (
  exam_id INTEGER NOT NULL REFERENCES exams(id) ON DELETE CASCADE,
  room_id INTEGER NOT NULL REFERENCES master_data(id) ON DELETE RESTRICT,
  PRIMARY KEY(exam_id, room_id)
);
CREATE TABLE exam_school_sessions (
  exam_id INTEGER NOT NULL REFERENCES exams(id) ON DELETE CASCADE,
  school_session_id INTEGER NOT NULL REFERENCES master_data(id) ON DELETE RESTRICT,
  PRIMARY KEY(exam_id, school_session_id)
);
