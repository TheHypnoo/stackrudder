# app

Schema changes are SQL files in migrations/, applied in file-name order by
migrate.Migrate on every start. Each applied file is recorded with its checksum.
Production has already applied everything in migrations/.
