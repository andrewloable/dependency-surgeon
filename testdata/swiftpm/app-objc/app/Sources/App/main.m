#import <Foundation/Foundation.h>
#import "Badge.h"

static int check(NSString *name, NSString *got, NSString *want) {
    BOOL ok = [got isEqualToString:want];
    printf("%s %s\n", ok ? "ok" : "FAIL", name.UTF8String);
    return ok ? 0 : 1;
}

int main(int argc, const char *argv[]) {
    @autoreleasepool {
        if (argc == 2 && strcmp(argv[1], "--self-test") == 0) {
            int failed = check(@"badge", BadgeText(@"  Ada Lovelace "), @"AL");
            failed += check(@"empty", BadgeText(@""), @"");
            return failed > 0 ? 1 : 0;
        }
        if (argc == 2) {
            printf("%s\n", BadgeText(@(argv[1])).UTF8String);
        }
    }
    return 0;
}
