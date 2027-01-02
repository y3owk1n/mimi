#import "session.h"

#import <CoreGraphics/CoreGraphics.h>
#import <Foundation/Foundation.h>

char *MimiCopyLoginSession(void) {
	@autoreleasepool {
		NSDictionary *session = CFBridgingRelease(CGSessionCopyCurrentDictionary());
		NSString *uuid = session[@"CGSSessionUniqueSessionUUID"];
		return uuid ? strdup(uuid.UTF8String) : NULL;
	}
}
