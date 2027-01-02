#pragma once

/// The UUID of the login session, for the caller to free, or NULL outside one.
/// macOS makes a new one at each login.
char *MimiCopyLoginSession(void);
