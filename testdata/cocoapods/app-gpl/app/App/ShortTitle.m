#import "ShortTitle.h"

#import <ExampleMiniLib/EXText.h>

NSString *ShortTitle(NSString *s) {
    return [EXText truncate:s to:20];
}
