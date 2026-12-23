-- A car profile for a Launcher device in car mode: the vehicle it is in (a pointer to a Maintenance asset, read only
-- with the reader's own permissions), the people who may be chosen as the driver, and which plain functions stay open
-- while driving. A new table, so nothing already stored changes; a device with no row has the strictest defaults.
CREATE TABLE launcher_car_profiles (
    device_id          TEXT PRIMARY KEY REFERENCES launcher_devices (id),
    vehicle_id         TEXT NOT NULL,
    drivers            TEXT NOT NULL,    -- JSON array of membership ids
    open_while_driving TEXT NOT NULL,    -- JSON array of function ids
    updated_by         TEXT NOT NULL,
    updated_at         TEXT NOT NULL
) STRICT;
