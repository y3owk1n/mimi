#ifndef SYSTRAY_H
#define SYSTRAY_H

#include <stdbool.h>

void MimiNativeLoop(void);
void MimiNativeLoopHeadless(void);
void MimiQuit(void);

void MimiSetTitle(const char *title);
void MimiSetDimmed(bool dimmed);
void MimiSetWarning(bool warning);
void MimiSetTooltip(const char *tooltip);
void MimiStartWorkspaceTitleObserver(void);
void MimiStopWorkspaceTitleObserver(void);
void MimiRefreshWorkspaceTitle(void);

void MimiAddMenuItem(int menuId, const char *title, short disabled, short checked);
void MimiAddSubMenuItem(int parentId, int menuId, const char *title, short disabled, short checked);
void MimiAddSeparator(int parentId);
void MimiAddSeparatorItem(int menuId);
void MimiSetItemHidden(int menuId, bool hidden);
void MimiSetItemChecked(int menuId, bool checked);
void MimiSetItemDisabled(int menuId, short disabled);
void MimiSetItemTitle(int menuId, const char *title);
void MimiSetItemSubtitle(int menuId, const char *subtitle);
void MimiSetItemShortcut(int menuId, const char *key);
void MimiShowAboutPanel(const char *version);

#endif
