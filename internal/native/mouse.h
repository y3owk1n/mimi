#pragma once

#include <stdint.h>

/// Start reporting the pointer's position to Go through goMouseMoved, in
/// window coordinates, on every move. Returns 1 when the tap is in place, 0
/// when the window server refused it, which it does without Accessibility.
int MimiMouseMonitorStart(void);
/// Stop reporting.
void MimiMouseMonitorStop(void);
/// The number of the window that a click at this point would go to, or 0 when
/// there is none. The window server answers. Safe from any thread.
uint32_t MimiWindowNumberAtPoint(double x, double y);
