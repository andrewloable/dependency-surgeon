#import "Badge.h"
#import <MiniObjc/MiniObjc.h>

NSString *BadgeText(NSString *name) {
    return [MOText initialsOf:[name mo_trimmed]];
}
