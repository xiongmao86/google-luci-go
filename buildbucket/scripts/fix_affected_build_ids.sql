update `cr-buildbucket.raw.completed_builds` b
set b.start_time = null
where
  b.start_time = timestamp('1970-01-01T00:00:00Z')