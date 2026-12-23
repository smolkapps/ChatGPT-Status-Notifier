# Papercuts

- 2026-12-23: Driving Firefox browser chrome through geckodriver: passing `-remote-allow-system-access` in `moz:firefoxOptions.args` is rejected. Start geckodriver with `--allow-system-access` instead.
- 2026-12-23: `moz/addon/install` needs an absolute path; a relative one fails with `NS_ERROR_FILE_UNRECOGNIZED_PATH`.
- Running the Firefox smoke against a relative add-on path fails with an opaque Marionette 500; `moz/addon/install` needs an absolute path.
