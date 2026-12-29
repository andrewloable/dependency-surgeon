#import <Foundation/Foundation.h>

#import <ExampleSwizzle/NSBundle+EXName.h>

static int Check(const char *name, BOOL ok) {
    printf("%s %s\n", ok ? "ok" : "FAIL", name);
    return ok ? 0 : 1;
}

static int SelfTest(void) {
    int failed = 0;
    failed += Check("category", [[NSBundle mainBundle].ex_name isEqualToString:@"example"]);
    // Uses the library without naming it.
    failed += Check("swapped", [[[NSBundle mainBundle] objectForInfoDictionaryKey:@"EXName"] isEqual:@"example"]);
    failed += Check("other key", [[NSBundle mainBundle] objectForInfoDictionaryKey:@"EXOther"] == nil);
    return failed > 0 ? 1 : 0;
}

int main(int argc, const char *argv[]) {
    @autoreleasepool {
        if (argc == 2 && strcmp(argv[1], "--self-test") == 0) {
            return SelfTest();
        }
        printf("%s\n", [NSBundle mainBundle].ex_name.UTF8String);
    }
    return 0;
}
