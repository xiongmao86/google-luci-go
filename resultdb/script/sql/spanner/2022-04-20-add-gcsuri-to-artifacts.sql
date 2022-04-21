-- Schema update script to add GcsUri to Artifacts
ALTER TABLE Artifacts ADD COLUMN GcsURI STRING(MAX);
