ALTER TABLE monitors DROP COLUMN private_location_ids;
DROP TABLE private_location_keys;
DROP TABLE private_locations;
ALTER TABLE plans DROP COLUMN max_private_locations;
