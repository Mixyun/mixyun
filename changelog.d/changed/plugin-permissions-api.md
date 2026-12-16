- Plugins' declared permissions are now enforced: a plugin may use the
  player, network, storage and notifications only when its manifest asks
  for them, and calls without the permission fail. Plugins may declare
  `apiMin` and `apiMax`, and Mixyun refuses to install or start a plugin
  whose plugin API range excludes its own.
