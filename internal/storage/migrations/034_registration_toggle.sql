-- Admin decides whether the public registration form is offered on the login page.
ALTER TABLE organizations ADD COLUMN registration_enabled INTEGER NOT NULL DEFAULT 1 CHECK(registration_enabled IN (0,1));
