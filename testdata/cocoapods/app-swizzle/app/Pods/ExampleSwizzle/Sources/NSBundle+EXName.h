// SPDX-License-Identifier: MIT
#import <Foundation/Foundation.h>

/// Gives every bundle a value for the key EXName, by swapping a method of NSBundle when the program loads.
@interface NSBundle (EXName)

/// The value for the key EXName.
- (NSString *)ex_name;

@end
