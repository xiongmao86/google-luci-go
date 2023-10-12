update `cr-buildbucket.raw.completed_builds` b
set b.start_time = null
where
  b.start_time = timestamp('1970-01-01T00:00:00Z') and
  b.create_time >= timestamp('2023-10-05 19:00:00.000000 UTC') and
  b.create_time <= timestamp('2023-10-11 15:00:00.000000 UTC')