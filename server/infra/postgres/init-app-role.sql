-- Läuft einmalig beim Anlegen des Compose-Volumes (als Superuser postgres).
-- Die Server-Rolle ist weder Superuser noch BYPASSRLS, sonst wäre die
-- Mandantentrennung per Row-Level-Security wirkungslos.
\getenv app_password TALVIX_DB_PASSWORD
CREATE ROLE talvix LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD :'app_password';
CREATE DATABASE talvix OWNER talvix;
