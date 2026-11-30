#import <Cocoa/Cocoa.h>

void tnexusActivateMainWindow(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[NSApp activateIgnoringOtherApps:YES];
		NSArray<NSWindow *> *windows = [NSApp windows];
		for (NSWindow *w in windows) {
			if ([w isMiniaturized]) {
				[w deminiaturize:nil];
			}
			if (![w isVisible] && ![w isMiniaturized]) {
				continue;
			}
			[w makeKeyAndOrderFront:nil];
			break;
		}
	});
}
