#import <Cocoa/Cocoa.h>
#import <objc/runtime.h>

extern void tnexusGoMarkAppTerminate(void);

static IMP tnexusOrigShouldTerminate = NULL;
static int tnexusTerminateHookInstalled = 0;

static NSApplicationTerminateReply tnexusSwizzledShouldTerminate(id self, SEL _cmd, NSApplication *sender) {
	// 仅打标，再交给 Wails 原逻辑（发 Q + Cancel）。真正弹确认在 Go BeforeClose。
	tnexusGoMarkAppTerminate();
	if (tnexusOrigShouldTerminate != NULL) {
		typedef NSApplicationTerminateReply (*TerminateFn)(id, SEL, NSApplication *);
		return ((TerminateFn)tnexusOrigShouldTerminate)(self, _cmd, sender);
	}
	return NSTerminateCancel;
}

static void tnexusHookClass(Class cls) {
	if (cls == Nil || tnexusTerminateHookInstalled) {
		return;
	}
	SEL sel = @selector(applicationShouldTerminate:);
	Method method = class_getInstanceMethod(cls, sel);
	if (method == NULL) {
		return;
	}
	tnexusOrigShouldTerminate = method_setImplementation(method, (IMP)tnexusSwizzledShouldTerminate);
	tnexusTerminateHookInstalled = 1;
}

void tnexusInstallAppTerminateHook(void) {
	if (tnexusTerminateHookInstalled) {
		return;
	}
	id del = [NSApp delegate];
	if (del != nil) {
		tnexusHookClass([del class]);
	}
	if (!tnexusTerminateHookInstalled) {
		tnexusHookClass(NSClassFromString(@"AppDelegate"));
	}
}
