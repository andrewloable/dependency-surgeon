// SPDX-License-Identifier: MIT
#import "NSBundle+EXName.h"

#import <objc/runtime.h>

@implementation NSBundle (EXName)

+ (void)load {
    Method old = class_getInstanceMethod(self, @selector(objectForInfoDictionaryKey:));
    Method new = class_getInstanceMethod(self, @selector(ex_objectForInfoDictionaryKey:));
    method_exchangeImplementations(old, new);
}

- (id)ex_objectForInfoDictionaryKey:(NSString *)key {
    if ([key isEqualToString:@"EXName"]) {
        return @"example";
    }
    // Not a loop: after the swap this name is the method of NSBundle.
    return [self ex_objectForInfoDictionaryKey:key];
}

- (NSString *)ex_name {
    return [self objectForInfoDictionaryKey:@"EXName"];
}

@end
