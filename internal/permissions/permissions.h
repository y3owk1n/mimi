#pragma once

int MimiCheckAccessibilityPermissions(void);
int MimiShowAccessibilityPermissionStartupAlert(void);
void MimiAccessibilityWasGranted(void);
int MimiShowConfigOnboardingAlert(const char *configPath);
