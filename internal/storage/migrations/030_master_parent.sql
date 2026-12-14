ALTER TABLE master_data ADD COLUMN parent_id INTEGER REFERENCES master_data(id) ON DELETE SET NULL;
CREATE INDEX master_data_parent ON master_data(parent_id);
