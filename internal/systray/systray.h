#ifndef SYSTRAY_H
#define SYSTRAY_H

void MimiNativeLoop(void);
void MimiNativeLoopHeadless(void);
void MimiQuit(void);

void MimiSetTitle(const char *title);
void MimiSetTooltip(const char *tooltip);
void MimiStartWorkspaceTitleObserver(void);
void MimiStopWorkspaceTitleObserver(void);
void MimiRefreshWorkspaceTitle(void);

void MimiAddMenuItem(int menuId, const char *title, short disabled, short checked);
void MimiAddSubMenuItem(int parentId, int menuId, const char *title, short disabled, short checked);
void MimiAddSeparator(int parentId);
void MimiSetItemDisabled(int menuId, short disabled);
void MimiSetItemTitle(int menuId, const char *title);
void MimiSetItemShortcut(int menuId, const char *key);
void MimiShowAboutPanel(const char *version);

#endif
