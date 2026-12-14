CREATE TABLE staff_room_assignments (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  room_id INTEGER NOT NULL REFERENCES master_data(id) ON DELETE RESTRICT,
  PRIMARY KEY(user_id, room_id)
);
CREATE INDEX staff_room_assignments_room ON staff_room_assignments(room_id, user_id);
