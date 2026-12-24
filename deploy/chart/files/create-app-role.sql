\getenv app_user APP_DB_USER
\getenv app_database APP_DB_NAME
\getenv app_password POSTGRES_PASSWORD
ALTER ROLE postgres PASSWORD NULL;
CREATE ROLE :"app_user" LOGIN PASSWORD :'app_password';
CREATE DATABASE :"app_database" OWNER :"app_user";
