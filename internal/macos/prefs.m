// The Preferences dialog, for the Go code in prefs.go.
//
// It's an alert (Save, Cancel) with tabs as its accessory view: General, a
// grid of labels and fields; API Keys; Secrets, the secret environment
// variables; Peers; Security; Sign-In, how long browsers stay signed in to
// llama-swap's web UI; Logs; and Tweaks, for settings that fit no other
// tab. The values go in and come back
// out as JSON, so the C interface is a single function and all the
// checking stays in Go. If what the user entered doesn't check out, Go
// shows the dialog again with their entries and the error.

#import <Security/Security.h>

#include "common.h"
#include "dialogs.h"
#include "prefs.h"
#include "trust.h"

// tableCell is a table cell for field, centred in its row (TODO item 58): a
// bare field would be stretched to the row's height, and draws its text at
// the top. The container is an NSTableCellView with field as its textField,
// which passes a selected row's look on to the text. rowForView: finds a row
// from any view inside it, so a field's action still finds its row. With a
// prefix (LLSL_ before an API key's name), the prefix comes first, fixed,
// then the field.
static NSTableCellView *tableCell(NSTextField *field, NSTextField *prefix) {
	NSTableCellView *cell = [[NSTableCellView alloc] init];
	cell.textField = field;
	NSArray<NSTextField *> *views = prefix != nil ? @[ prefix, field ] : @[ field ];
	NSMutableArray<NSLayoutConstraint *> *c = [NSMutableArray array];
	for (NSTextField *v in views) {
		v.translatesAutoresizingMaskIntoConstraints = NO;
		[cell addSubview:v];
		[c addObject:[v.centerYAnchor constraintEqualToAnchor:cell.centerYAnchor]];
	}
	// Constraints place a field by its alignment rect, which is inset from its
	// frame (2 points each side); the frames go edge to edge, as a bare
	// field's did, so the text lines up with the column's heading.
	NSTextField *first = views.firstObject;
	[c addObject:[first.leadingAnchor constraintEqualToAnchor:cell.leadingAnchor constant:first.alignmentRectInsets.left]];
	if (prefix != nil) {
		[c addObject:[field.leadingAnchor constraintEqualToAnchor:prefix.trailingAnchor]];
		[prefix setContentHuggingPriority:NSLayoutPriorityDefaultHigh forOrientation:NSLayoutConstraintOrientationHorizontal];
	}
	// The field takes the rest of the column, and gives way first when the
	// column is narrower than its text.
	[c addObject:[cell.trailingAnchor constraintEqualToAnchor:field.trailingAnchor constant:field.alignmentRectInsets.right]];
	[field setContentHuggingPriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
	[field setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
	[NSLayoutConstraint activateConstraints:c];
	return cell;
}

// fieldOf is the text field in a cell tableCell made, or nil for any other
// cell (a checkbox, say).
static NSTextField *fieldOf(NSView *cell) {
	return [cell isKindOfClass:[NSTableCellView class]] ? ((NSTableCellView *)cell).textField : nil;
}

// editCell starts editing the field in a table's cell, as a click on it
// does. Not editColumn:row:, which tries to make the container itself the
// first responder; it declines, and AppKit moved on to whatever came next in
// the dialog's Tab order, a field outside the table or none.
static void editCell(NSTableView *t, NSInteger column, NSInteger row) {
	[t.window makeFirstResponder:fieldOf([t viewAtColumn:column row:row makeIfNecessary:YES])];
}

// editableField is the field in a cell of t, if it's there and editable.
static NSTextField *editableField(NSTableView *t, NSInteger column, NSInteger row) {
	NSTextField *f = fieldOf([t viewAtColumn:column row:row makeIfNecessary:YES]);
	return f.editable ? f : nil;
}

// tabAcross moves editing on to the next cell of t with an editable field,
// as a spreadsheet does (TODO item 61): Tab to the next in the row (a name
// to its value), then the next row's first; Shift-Tab back. Otherwise Tab
// would end the edit and select the table. It reports whether it moved:
// past the first or last cell it doesn't, and Tab leaves the table as before.
// For a cell field's delegate, from control:textView:doCommandBySelector:.
static BOOL tabAcross(NSTableView *t, NSControl *control, SEL command) {
	NSInteger step = command == @selector(insertTab:) ? 1 : command == @selector(insertBacktab:) ? -1 : 0;
	NSInteger row = [t rowForView:control], column = [t columnForView:control], columns = t.numberOfColumns;
	if (step == 0 || row < 0 || column < 0) {
		return NO;
	}
	// The cells in reading order, row by row.
	for (NSInteger i = row * columns + column + step; i >= 0 && i < t.numberOfRows * columns; i += step) {
		NSInteger r = i / columns, c = i % columns;
		NSTextField *f = editableField(t, c, r);
		if (f == nil) {
			continue; // a checkbox, or a field that's off
		}
		if (r != row) {
			// Finish this edit before the selection moves, as a click on
			// another row would, then find the field again: a new
			// selection can redraw its cells (Show's, say).
			[t.window makeFirstResponder:nil];
			[t selectRowIndexes:[NSIndexSet indexSetWithIndex:(NSUInteger)r] byExtendingSelection:NO];
			[t scrollRowToVisible:r];
			f = fieldOf([t viewAtColumn:c row:r makeIfNecessary:YES]);
		}
		[t.window makeFirstResponder:f];
		return YES;
	}
	return NO;
}

// returnEdits is for a monitor of the dialog's key presses: Return on a
// table's selected row, while the table has the focus, starts editing the
// row's first field, as Return renames in Finder, rather than pressing Save
// (TODO item 61). It has to be a monitor: the Save button takes Return
// before the table would see it. Anywhere else, Return is still Save.
static NSEvent *returnEdits(NSEvent *e) {
	NSTableView *t = (NSTableView *)e.window.firstResponder;
	NSEventModifierFlags held = e.modifierFlags & (NSEventModifierFlagCommand | NSEventModifierFlagOption |
	                                               NSEventModifierFlagControl | NSEventModifierFlagShift);
	NSString *key = e.charactersIgnoringModifiers;
	if (![t isKindOfClass:[NSTableView class]] || t.selectedRow < 0 || held != 0 ||
	    !([key isEqual:@"\r"] || [key isEqual:@"\x03"])) { // Return, or Enter on a keypad
		return e;
	}
	for (NSInteger c = 0; c < t.numberOfColumns; c++) {
		NSTextField *f = editableField(t, c, t.selectedRow);
		if (f != nil) {
			[t.window makeFirstResponder:f];
			return nil; // used up
		}
	}
	return e; // nothing to edit here (the models list, say): Save
}

// LSLTableView is a table that selects its first row when Tab brings the
// focus to it with none selected (TODO item 61). A table shows the focus
// only through its selected row, so otherwise it arrived unseen, and Tab
// seemed to skip the table until a row had been chosen.
@interface LSLTableView : NSTableView
@end

@implementation LSLTableView
- (BOOL)becomeFirstResponder {
	if (![super becomeFirstResponder]) {
		return NO;
	}
	// Only for a key (Tab, Shift-Tab): a click picks its own row, and one
	// below the rows leaves none selected.
	if (NSApp.currentEvent.type == NSEventTypeKeyDown && self.numberOfSelectedRows == 0 && self.numberOfRows > 0) {
		[self selectRowIndexes:[NSIndexSet indexSetWithIndex:0] byExtendingSelection:NO];
	}
	return YES;
}
@end

// LSLSecretTable runs one table of named values and its buttons: the API
// keys and the secret environment variables, whose values are secret, or
// Environment, whose values aren't (plain). AppKit asks an object for a
// table's rows and cells, and reports edits and clicks to it, so each table
// has one.
@interface LSLSecretTable : NSObject <NSTableViewDataSource, NSTableViewDelegate, NSTextFieldDelegate>
// The rows: each a dictionary with "name" and "value".
@property(strong) NSMutableArray<NSMutableDictionary *> *rows;
@property(strong) NSString *prefix; // shown before each name: LLSL_ for keys, none for variables
@property BOOL capitals;            // names are turned into capitals (keys)
@property BOOL generates;           // + fills in a new random key, and Generate makes another (keys)
@property BOOL plain;               // values shown as typed, with no Show (Environment)
@property(copy) NSString *placeholder;
@property(copy) void (^namesChanged)(void); // after a name changes, or a row comes or goes
@property(copy) NSTimeInterval (^clearAfter)(void); // how long a copied value stays (the Tweaks tab)
// The API keys' Access column (TODO item 96): each row may have an
// "access", what the key may use, which the controller edits below the
// table for the selected row; accessText is the column's text for a row.
@property BOOL hasAccess;
@property(copy) NSString * (^accessText)(NSDictionary *row);
@property(copy) void (^selectionChanged)(void); // after another row is selected, or none
@property(strong) NSTableView *table;
// The buttons that act on the selected row, greyed out without one.
@property(strong) NSButton *remover;
@property(strong) NSButton *generator;
@property(strong) NSButton *show;
@property(strong) NSButton *copier; // Copy; not "copyButton", which ARC would take for a copy method
@property NSInteger revealed;       // the row whose value is shown, or -1
- (void)updateButtons;
- (void)refreshAccess;
@end

@implementation LSLSecretTable
- (instancetype)initWithRows:(id)rows {
	self = [super init];
	self.rows = [NSMutableArray array];
	if ([rows isKindOfClass:[NSArray class]]) {
		for (id r in rows) {
			if ([r isKindOfClass:[NSDictionary class]]) {
				id name = r[@"name"], value = r[@"value"], access = r[@"access"];
				NSMutableDictionary *row = [@{
					@"name" : [name isKindOfClass:[NSString class]] ? name : @"",
					@"value" : [value isKindOfClass:[NSString class]] ? value : @"",
				} mutableCopy];
				if ([access isKindOfClass:[NSDictionary class]]) {
					row[@"access"] = [access mutableCopy];
				}
				[self.rows addObject:row];
			}
		}
	}
	self.prefix = @"";
	self.revealed = -1;
	return self;
}

- (NSInteger)numberOfRowsInTableView:(NSTableView *)tableView {
	return (NSInteger)self.rows.count;
}

- (NSView *)tableView:(NSTableView *)tableView viewForTableColumn:(NSTableColumn *)column row:(NSInteger)row {
	NSMutableDictionary *r = self.rows[(NSUInteger)row];
	if ([column.identifier isEqual:@"name"]) {
		NSTextField *name = [self cellField:r[@"name"] secure:NO action:@selector(nameEdited:)];
		name.placeholderString = self.placeholder;
		if (self.prefix.length == 0) {
			return tableCell(name, nil);
		}
		// The prefix, fixed, then the editable rest of the name.
		NSTextField *prefix = [NSTextField labelWithString:self.prefix];
		prefix.textColor = NSColor.secondaryLabelColor;
		return tableCell(name, prefix);
	}
	if ([column.identifier isEqual:@"access"]) {
		// Not editable, so Tab and Return pass it by.
		NSTextField *access = [NSTextField labelWithString:self.accessText ? self.accessText(r) : @""];
		access.textColor = NSColor.secondaryLabelColor;
		return tableCell(access, nil);
	}
	// The value: dots, unless it's plain or the row Show revealed.
	NSTextField *value = [self cellField:r[@"value"] secure:(!self.plain && row != self.revealed) action:@selector(valueEdited:)];
	value.font = [NSFont monospacedSystemFontOfSize:NSFont.smallSystemFontSize weight:NSFontWeightRegular];
	return tableCell(value, nil);
}

// cellField is an editable field without a border, for a table cell. Its
// action reports the edit when editing ends, not only on Return.
- (NSTextField *)cellField:(NSString *)value secure:(BOOL)secure action:(SEL)action {
	NSTextField *f = secure ? [[NSSecureTextField alloc] init] : [[NSTextField alloc] init];
	f.stringValue = value ?: @"";
	f.bordered = NO;
	f.drawsBackground = NO;
	f.editable = YES;
	f.target = self;
	f.action = action;
	f.delegate = self; // for Tab (control:textView:doCommandBySelector:)
	f.cell.sendsActionOnEndEditing = YES;
	f.cell.scrollable = YES;
	return f;
}

// Tab and Shift-Tab move between the table's cells.
- (BOOL)control:(NSControl *)control textView:(NSTextView *)textView doCommandBySelector:(SEL)command {
	return tabAcross(self.table, control, command);
}

- (void)nameEdited:(NSTextField *)sender {
	NSInteger row = [self.table rowForView:sender];
	if (row < 0 || row >= (NSInteger)self.rows.count) {
		return;
	}
	NSString *name = [sender.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
	if (self.capitals) {
		name = name.uppercaseString; // key names are capitals; Go checks the rest
	}
	sender.stringValue = name;
	self.rows[(NSUInteger)row][@"name"] = name;
	[self changed];
}

- (void)valueEdited:(NSTextField *)sender {
	NSInteger row = [self.table rowForView:sender];
	if (row >= 0 && row < (NSInteger)self.rows.count) {
		self.rows[(NSUInteger)row][@"value"] = sender.stringValue;
	}
	[self updateButtons];
}

// −, Generate and Show act on the selected row, and Copy on its value, so
// each is greyed out without one.
- (void)updateButtons {
	NSInteger row = self.table.selectedRow;
	BOOL selected = row >= 0 && row < (NSInteger)self.rows.count;
	self.remover.enabled = selected;
	self.generator.enabled = selected;
	self.show.enabled = selected;
	self.copier.enabled = selected && [self.rows[(NSUInteger)row][@"value"] length] > 0;
}

// Copy puts the selected row's value on the clipboard for a while, as it
// stands in the table, unsaved edits included (clipboard.m).
- (void)putOnClipboard:(id)sender {
	[self.table.window makeFirstResponder:nil]; // finish an edit first, so it's what's copied
	NSInteger row = self.table.selectedRow;
	NSString *value = row >= 0 && row < (NSInteger)self.rows.count ? self.rows[(NSUInteger)row][@"value"] : @"";
	if (value.length == 0) {
		NSBeep();
		return;
	}
	lsl_copy_secret(value, self.clearAfter ? self.clearAfter() : 90);
}

- (void)changed {
	if (self.namesChanged) {
		self.namesChanged();
	}
}

// Moving to another row hides a revealed value again.
- (void)tableViewSelectionDidChange:(NSNotification *)notification {
	[self reveal:-1];
	[self updateButtons];
	if (self.selectionChanged) {
		self.selectionChanged();
	}
}

// refreshAccess updates the Access column's text in place: cells replaced
// while the window's Tab order includes them leave AppKit pointers it loses.
- (void)refreshAccess {
	NSInteger column = [self.table columnWithIdentifier:@"access"];
	if (column < 0) {
		return;
	}
	for (NSInteger row = 0; row < (NSInteger)self.rows.count; row++) {
		NSTextField *f = fieldOf([self.table viewAtColumn:column row:row makeIfNecessary:NO]);
		f.stringValue = self.accessText ? self.accessText(self.rows[(NSUInteger)row]) : @"";
	}
}

// reveal shows row's value in plain text (-1 for none), and hides any other.
- (void)reveal:(NSInteger)row {
	NSInteger before = self.revealed;
	self.revealed = row;
	NSMutableIndexSet *rows = [NSMutableIndexSet indexSet];
	for (NSNumber *r in @[ @(before), @(row) ]) {
		if (r.integerValue >= 0 && r.integerValue < (NSInteger)self.rows.count) {
			[rows addIndex:(NSUInteger)r.integerValue];
		}
	}
	[self.table reloadDataForRowIndexes:rows columnIndexes:[NSIndexSet indexSetWithIndex:1]];
	self.show.title = row >= 0 ? @"Hide" : @"Show";
}

- (void)showValue:(id)sender {
	NSInteger row = self.table.selectedRow;
	[self reveal:(self.revealed >= 0 || row < 0) ? -1 : row];
}

// newKey is a random key, in the form llama-swap's example config suggests:
// "sk-" and 48 random bytes in base64.
static NSString *newKey(void) {
	uint8_t bytes[48];
	if (SecRandomCopyBytes(kSecRandomDefault, sizeof bytes, bytes) != errSecSuccess) {
		return @"";
	}
	NSString *b64 = [[NSData dataWithBytes:bytes length:sizeof bytes] base64EncodedStringWithOptions:0];
	return [@"sk-" stringByAppendingString:b64];
}

// newSessionSecret is a random secret for llama-swap's session cookies
// (TODO item 97): 32 random bytes in base64, 44 characters, past the 32
// it needs.
static NSString *newSessionSecret(void) {
	uint8_t bytes[32];
	if (SecRandomCopyBytes(kSecRandomDefault, sizeof bytes, bytes) != errSecSuccess) {
		return @"";
	}
	return [[NSData dataWithBytes:bytes length:sizeof bytes] base64EncodedStringWithOptions:0];
}

// + adds a row (with a new random key, for keys) and starts editing its
// name.
- (void)addRow:(id)sender {
	[self.table.window makeFirstResponder:nil]; // finish any edit first
	[self.rows addObject:[@{@"name" : @"", @"value" : self.generates ? newKey() : @""} mutableCopy]];
	NSInteger row = (NSInteger)self.rows.count - 1;
	[self.table reloadData];
	[self.table selectRowIndexes:[NSIndexSet indexSetWithIndex:(NSUInteger)row] byExtendingSelection:NO];
	editCell(self.table, 0, row);
	[self changed];
}

- (void)removeRow:(id)sender {
	NSInteger row = self.table.selectedRow;
	if (row < 0) {
		return;
	}
	[self.table.window makeFirstResponder:nil];
	[self.rows removeObjectAtIndex:(NSUInteger)row];
	self.revealed = -1;
	self.show.title = @"Show";
	[self.table reloadData];
	[self updateButtons];
	[self changed];
}

// Generate replaces the selected key with a new random one.
- (void)generate:(id)sender {
	NSInteger row = self.table.selectedRow;
	if (row < 0) {
		return;
	}
	[self.table.window makeFirstResponder:nil];
	self.rows[(NSUInteger)row][@"value"] = newKey();
	[self.table reloadDataForRowIndexes:[NSIndexSet indexSetWithIndex:(NSUInteger)row]
	                      columnIndexes:[NSIndexSet indexSetWithIndex:1]];
	[self updateButtons];
}

// json is the rows, for the dialog's reply, with each key's access if
// it's limited.
- (NSArray *)json {
	NSMutableArray *out = [NSMutableArray array];
	for (NSDictionary *r in self.rows) {
		NSMutableDictionary *o = [@{@"name" : r[@"name"], @"value" : r[@"value"]} mutableCopy];
		if (self.hasAccess && [r[@"access"] isKindOfClass:[NSDictionary class]]) {
			o[@"access"] = r[@"access"];
		}
		[out addObject:o];
	}
	return out;
}
@end

// LSLPeers runs the Peers tab: a table of peers (name and URL), and for the
// selected one, its key (one of the secret variables) and a checklist of
// its models. A provider can serve hundreds of models, so the checklist is a
// table, which only draws the rows on screen, with a filter, and buttons
// that act on the rows the filter shows. Fetch models asks the app's Go
// code, off the main thread, which asks the peer.
@interface LSLPeers : NSObject <NSTableViewDataSource, NSTableViewDelegate, NSSearchFieldDelegate>
// Each peer: "name", "url", "key" (a secret variable's name, or "") and
// "models", each model a dictionary with "id" and "on" (ticked).
@property(strong) NSMutableArray<NSMutableDictionary *> *peers;
@property(strong) NSMutableArray<NSMutableDictionary *> *shown; // the selected peer's models the filter shows
@property(strong) NSTableView *table;                           // the peers
@property(strong) NSTableView *list;                            // the selected peer's models
@property(strong) NSSearchField *filter;
@property(strong) NSPopUpButton *key;
@property(strong) NSButton *fetch;
@property(strong) NSProgressIndicator *spinner;
@property(strong) NSTextField *status;
@property(strong) NSTextField *count;
@property(strong) NSTextField *addField;
// The selected peer's timeouts, in seconds, and the ones a new peer starts
// with: llama-swap's defaults.
@property(strong) NSTextField *responseHeader;
@property(strong) NSTextField *connect;
@property(strong) NSTextField *keepalive;
@property(strong) NSDictionary *timeoutDefaults;
@property(strong) NSArray<NSControl *> *detail; // usable while a peer is selected
@property(strong) NSArray<NSControl *> *all;    // usable with the managed folder
@property(strong) NSTextField *managedHint;
@property(weak) LSLSecretTable *vars; // the secret variables: the key menu, and the key's value for Fetch
@property(nonatomic) BOOL managed;
- (void)showSelected;
- (void)refreshKeys;
- (NSArray *)json;
@end

// LSLPrefsController runs the rest of the dialog that calls back: the
// Choose… buttons, Tab in the multi-line fields, and the popup choosing the
// key the app uses.
// LSLLifetime is one of the Sign-In tab's lifetimes (TODO item 97): a
// slider between fixed stops, the value beside it, and a Never box that
// greys the slider out. A value set by hand between two stops is kept, and
// shown as it is, until the slider moves.
@interface LSLLifetime : NSObject
@property(strong) NSSlider *slider;
@property(strong) NSTextField *value;
@property(strong) NSButton *never;
@property(copy) NSArray<NSNumber *> *stops;
@property NSInteger minutes;              // the slider's value, kept while Never is ticked
@property(copy) void (^changed)(LSLLifetime *); // after the user moves it, or ticks Never
- (instancetype)initWithStops:(NSArray<NSNumber *> *)stops minutes:(NSInteger)minutes otherwise:(NSInteger)fallback;
- (NSInteger)current; // in minutes, 0 for never
- (void)setTo:(NSInteger)minutes;
- (void)setEnabled:(BOOL)on;
@end

@interface LSLPrefsController : NSObject <NSTextViewDelegate, NSTextFieldDelegate>
@property(strong) NSTextField *binary;
@property(strong) NSTextField *config;
@property(strong) NSTextField *launcherLog;
@property(strong) NSTextField *ownLog; // llama-swap's own log
@property(strong) NSButton *chooseOwnLog;
@property(strong) NSPopUpButton *logMode;
@property(strong) LSLSecretTable *env; // Environment, on the General tab
@property(strong) LSLSecretTable *keys;
@property(strong) LSLSecretTable *vars;
@property(strong) NSPopUpButton *appKey;
@property(strong) LSLPeers *peers; // the Peers tab
// The Security tab: which web pages may use llama-swap.
@property(strong) NSButton *corsRestrict;
@property(strong) NSTextView *corsOrigins;
@property(strong) NSButton *corsCredentials;
@property(strong) NSButton *corsPrivate;
@property(strong) NSTextField *corsMaxAge;
@property(strong) NSTextField *corsHint;
// The General tab's address and port, and the Security tab's HTTPS (TODO
// item 35): the box, the two files and their Choose… buttons, the address
// for links, and the status line, which Go writes (lsl_describe_https).
@property(strong) NSTextField *listenHost;
@property(strong) NSTextField *listenPort;
@property(strong) NSButton *httpsBox;
@property(strong) NSTextField *httpsCert;
@property(strong) NSTextField *httpsKey;
@property(strong) NSButton *httpsChooseCert;
@property(strong) NSButton *httpsChooseKey;
@property(strong) NSTextField *httpsLink;
@property(strong) NSTextField *httpsStatus;
// The certificate the app makes (TODO item 95, beta): the menu choosing it
// over the files, Export and Trust on This Mac (shown for it alone), and
// its authority's file and trust, from Go's report.
@property(strong) NSPopUpButton *httpsSource;
@property(strong) NSView *httpsAuthorityRow;
@property(strong) NSButton *httpsExport;
@property(strong) NSButton *httpsTrust;
@property(copy) NSString *authorityPath;
@property BOOL authorityTrusted;
// The config folder: the menu, the field, and the user's own folder, kept
// while the field shows the app's managed one.
@property(strong) NSPopUpButton *dirMode;
@property(strong) NSTextField *configDir;
@property(strong) NSButton *chooseDir;
@property(strong) NSButton *showDir;
@property(copy) NSString *ownDir;
@property(copy) NSString *managedDir;
@property(copy) NSString *lastMode;
// The API Keys tab's access for the selected key (TODO item 96): everything,
// or only what's ticked, with the model patterns; the hint says why it
// can't be changed, when it can't. The version is llama-swap's, from Go: a
// key can be limited from v281.
@property(strong) NSTextField *accessTitle;
@property(strong) NSButton *accessAll;
@property(strong) NSButton *accessSome;
@property(strong) NSButton *accessOperator;
@property(strong) NSButton *accessInference;
@property(strong) NSButton *accessUpstream;
@property(strong) NSTextField *accessModelsLabel;
@property(strong) NSTextView *accessModels;
@property(strong) NSTextField *accessHint;
@property NSInteger llamaSwapVersion;
// Require these keys, which needs the managed folder, and the hint under it.
@property(strong) NSButton *manageKeys;
@property(strong) NSTextField *manageKeysHint;
@property(copy) NSString *keysExample;
// The Tweaks tab's two pause boxes: the second needs the first.
@property(strong) NSButton *keepPaused;
@property(strong) NSButton *keepPausedApp;
// Native notifications, and the hint under it while macOS blocks them.
@property(strong) NSButton *notifications;
@property(strong) NSTextField *notificationsHint;
@property BOOL notificationsBlocked;
// Restart on update, only for a copy Homebrew manages, and the
// notification after one, which needs it and Native notifications.
@property(strong) NSButton *restartOnUpdate;
@property(strong) NSButton *notifyOnRestart;
@property BOOL homebrewManaged;
@property(copy) NSString *homebrewHelp;
// The GPU's memory limit (TODO item 51): the box, the field in GB, and the
// warning under it, which follows what's typed; usable is NO where the
// limit can't be changed. The bounds are Go's, checked again on Save.
@property(strong) NSButton *wiredBox;
@property(strong) NSTextField *wiredField;
@property(strong) NSTextField *wiredWarning;
@property BOOL wiredUsable;
@property NSInteger wiredTotal, wiredSuggested, wiredMin, wiredMax;
// The Sign-In tab (TODO item 97): the two lifetimes, their labels, the box
// that keeps sign-ins across restarts, its secret (a dotted field and a
// plain one for Show, one of them hidden) and buttons, and the hint. It
// needs the managed folder, and llama-swap sessionVersion or later.
@property(strong) LSLLifetime *sessionIdle;
@property(strong) LSLLifetime *sessionLife;
@property(copy) NSArray<NSTextField *> *sessionLabels;
@property(strong) NSButton *sessionKeep;
@property(strong) NSTextField *sessionSecretLabel;
@property(strong) NSSecureTextField *sessionSecret;
@property(strong) NSTextField *sessionSecretPlain;
@property(strong) NSButton *sessionGenerate;
@property(strong) NSButton *sessionShow;
@property(strong) NSButton *sessionCopy;
@property(strong) NSTextField *sessionHint;
@property NSInteger sessionVersion;
@property(copy) NSTimeInterval (^clearAfter)(void); // the Tweaks tab's choice, for Copy
- (void)signInChanged;
- (void)lifetimeChanged:(LSLLifetime *)moved;
- (NSString *)sessionSecretValue;
@end

static NSString *string(NSDictionary *d, NSString *key); // below, with the other helpers

@implementation LSLPrefsController
- (void)chooseBinary:(id)sender {
	[self choose:@"Choose the llama-swap binary" into:self.binary startingIn:@"/opt/homebrew/bin"];
}
- (void)chooseConfig:(id)sender {
	[self choose:@"Choose the llama-swap config file" into:self.config startingIn:NSHomeDirectory()];
}
- (void)chooseLauncherLog:(id)sender {
	[self chooseLog:@"Choose the launcher log, or a folder to put it in" into:self.launcherLog];
}
- (void)chooseOwnLog:(id)sender {
	[self chooseLog:@"Choose llama-swap's log, or a folder to put it in" into:self.ownLog];
}
- (void)chooseConfigDir:(id)sender {
	NSString *start = self.configDir.stringValue.length > 0 ? self.configDir.stringValue.stringByExpandingTildeInPath : NSHomeDirectory();
	char *path = lsl_choose_file("Choose the folder of config files for llama-swap", start.UTF8String, 0, 2);
	if (path != NULL) {
		self.configDir.stringValue = [NSString stringWithUTF8String:path].stringByAbbreviatingWithTildeInPath;
		free(path);
	}
}
// showConfigDir opens the folder in the Finder. The managed one may not
// exist until llama-swap first starts with it, so it's made here if need be,
// readable by the user alone, as the app makes it.
- (void)showConfigDir:(id)sender {
	NSString *dir = self.configDir.stringValue.stringByExpandingTildeInPath;
	if (dir.length == 0) {
		return;
	}
	if ([dir isEqual:self.managedDir]) {
		[NSFileManager.defaultManager createDirectoryAtPath:dir withIntermediateDirectories:YES
		                                         attributes:@{NSFilePosixPermissions : @0700} error:nil];
	}
	// Only a folder: opening a file would run whatever opens it, as a
	// double-click would, and a path typed by hand could name one.
	BOOL folder = NO;
	if (![NSFileManager.defaultManager fileExistsAtPath:dir isDirectory:&folder] || !folder) {
		NSBeep();
		return;
	}
	[NSWorkspace.sharedWorkspace openURL:[NSURL fileURLWithPath:dir isDirectory:YES]];
}
// dirModeChanged sets up the field for the folder chosen in the menu: the
// user's own, editable; the app's, greyed out; or none. Require these keys,
// on the API Keys tab, works only with the app's folder.
- (void)dirModeChanged:(id)sender {
	NSString *mode = self.dirMode.selectedItem.representedObject;
	if ([self.lastMode isEqual:@"own"]) {
		self.ownDir = self.configDir.stringValue; // kept for switching back
	}
	self.lastMode = mode;
	BOOL own = [mode isEqual:@"own"], managed = [mode isEqual:@"managed"];
	self.configDir.stringValue = own ? self.ownDir : managed ? self.managedDir.stringByAbbreviatingWithTildeInPath : @"";
	self.configDir.enabled = own;
	self.configDir.toolTip = managed ? self.managedDir : nil; // the field may cut it short
	self.chooseDir.enabled = own;
	self.showDir.enabled = own || managed;
	self.manageKeys.enabled = managed;
	[self keysChanged:nil];          // limiting a key needs the managed folder
	[self.peers setManaged:managed]; // peers, too, are written to the managed folder
	[self corsChanged:nil];
	self.manageKeysHint.stringValue = managed
		? [NSString stringWithFormat:@"The app gives them to llama-swap through its managed config folder. "
		                             @"Otherwise, list them in llama-swap's config yourself:\n%@", self.keysExample]
		: [NSString stringWithFormat:@"Needs Config folder: Managed by the app, on the General tab. "
		                             @"Until then, list them in llama-swap's config yourself:\n%@", self.keysExample];
}
// corsChanged enables the Security tab's settings: all of them need the
// managed folder, and llama-swap takes the rest only with a list of pages.
- (void)corsChanged:(id)sender {
	BOOL managed = [self.dirMode.selectedItem.representedObject isEqual:@"managed"];
	BOOL on = managed && self.corsRestrict.state == NSControlStateValueOn;
	self.corsRestrict.enabled = managed;
	self.corsOrigins.editable = on;
	self.corsOrigins.textColor = on ? NSColor.labelColor : NSColor.secondaryLabelColor;
	self.corsCredentials.enabled = on;
	self.corsPrivate.enabled = on;
	self.corsMaxAge.enabled = on;
	self.corsHint.stringValue = managed
		? @"The app writes these to llama-swap's security.cors, in its managed config folder. Pages listed in your own "
		  @"config count too; a switch or cache time set differently there stops llama-swap from loading."
		: @"Needs Config folder: Managed by the app, on the General tab. Until then, any page may use llama-swap, "
		  @"unless its own config says otherwise.";
}

// httpsToggled follows the HTTPS box: the port switches between llama-swap's
// two defaults, 8080 for HTTP and 8443 for HTTPS, while it's one of them; any
// other port is the user's choice and stays.
- (void)httpsToggled:(id)sender {
	BOOL on = self.httpsBox.state == NSControlStateValueOn;
	NSString *port = [self.listenPort.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceCharacterSet];
	if (on && [port isEqual:@"8080"]) {
		self.listenPort.stringValue = @"8443";
	} else if (!on && [port isEqual:@"8443"]) {
		self.listenPort.stringValue = @"8080";
	}
	self.listenPort.placeholderString = on ? @"8443" : @"8080";
	[self httpsChanged];
}

// httpsChanged asks Go what the HTTPS section's fields make, and shows it:
// the box can be ticked only while llama-swap listens beyond this Mac (or
// unticked, if it is), the files and address are usable while it's ticked,
// and the status line and the address's placeholder follow.
- (void)httpsChanged {
	BOOL on = self.httpsBox.state == NSControlStateValueOn;
	BOOL made = self.httpsSource.selectedTag == 1;
	NSDictionary *query = @{
		@"on" : on ? @YES : @NO,
		@"madeByApp" : made ? @YES : @NO,
		@"certificate" : self.httpsCert.stringValue,
		@"key" : self.httpsKey.stringValue,
		@"linkHost" : self.httpsLink.stringValue,
		@"listenHost" : self.listenHost.stringValue,
		@"listenPort" : self.listenPort.stringValue,
	};
	NSData *json = [NSJSONSerialization dataWithJSONObject:query options:0 error:nil];
	char *reply = lsl_describe_https((char *)[[NSString alloc] initWithData:json encoding:NSUTF8StringEncoding].UTF8String);
	NSDictionary *r = [NSJSONSerialization JSONObjectWithData:[NSData dataWithBytes:reply length:strlen(reply)] options:0 error:nil];
	free(reply);
	if (![r isKindOfClass:[NSDictionary class]]) {
		return;
	}
	self.httpsBox.enabled = [r[@"usable"] boolValue] || on;
	self.httpsSource.enabled = self.httpsBox.enabled;
	for (NSControl *c in @[ self.httpsCert, self.httpsKey, self.httpsChooseCert, self.httpsChooseKey ]) {
		c.enabled = on && !made; // the made certificate's files are the app's
	}
	self.httpsLink.enabled = on;
	self.authorityPath = string(r, @"authority");
	self.authorityTrusted = [r[@"trusted"] boolValue];
	self.httpsAuthorityRow.hidden = !made;
	self.httpsExport.enabled = self.httpsTrust.enabled = self.authorityPath.length > 0;
	self.httpsTrust.title = self.authorityTrusted ? @"Stop Trusting on This Mac…" : @"Trust on This Mac…";
	self.httpsLink.placeholderString = string(r, @"placeholder");
	self.httpsStatus.stringValue = string(r, @"status");
	self.httpsStatus.textColor = [r[@"problem"] boolValue] ? NSColor.systemRedColor : NSColor.secondaryLabelColor;
	self.httpsStatus.hidden = self.httpsStatus.stringValue.length == 0;
}
- (void)chooseCertificate:(id)sender {
	[self choose:@"Choose the certificate (PEM, best the bundle with its chain)" into:self.httpsCert startingIn:NSHomeDirectory()];
	[self httpsChanged];
}
// exportAuthority saves a copy of the authority's certificate where the
// user chooses, for other Macs, iPhones and browsers to trust. It's
// public: it holds no key.
- (void)exportAuthority:(id)sender {
	NSString *from = self.authorityPath;
	if (from.length == 0) {
		return;
	}
	char *to = lsl_save_file("Save the app's local authority's certificate, for other devices and browsers to trust",
	                         NSHomeDirectory().UTF8String, "Llama Swap Launcher local authority.pem");
	if (to == NULL) {
		return;
	}
	NSString *dest = [NSString stringWithUTF8String:to];
	free(to);
	NSError *err = nil;
	[NSFileManager.defaultManager removeItemAtPath:dest error:nil]; // the panel asked before replacing it
	if (![NSFileManager.defaultManager copyItemAtPath:from toPath:dest error:&err]) {
		lsl_alert("Couldn't save the certificate", err.localizedDescription.UTF8String, NULL);
	}
}

// trustAuthority trusts the authority on this Mac, or stops trusting it
// (trust.m). macOS asks for the password meanwhile, so it runs off the
// main thread, and the section is brought up to date through the run loop,
// whose common modes include the dialog's.
- (void)trustAuthority:(id)sender {
	NSString *path = self.authorityPath;
	BOOL trust = !self.authorityTrusted;
	self.httpsTrust.enabled = NO;
	__weak LSLPrefsController *weak = self;
	dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
		char *err = lsl_trust_authority(path.UTF8String, trust);
		NSString *problem = err ? [NSString stringWithUTF8String:err] : nil;
		free(err);
		CFRunLoopPerformBlock(CFRunLoopGetMain(), kCFRunLoopCommonModes, ^{
			[weak httpsChanged];
			if (problem.length > 0) {
				lsl_alert(trust ? "Couldn't trust the authority" : "Couldn't stop trusting the authority", problem.UTF8String, NULL);
			}
		});
		CFRunLoopWakeUp(CFRunLoopGetMain());
	});
}

- (void)httpsSourceChanged:(id)sender {
	[self httpsChanged];
}

- (void)chooseKey:(id)sender {
	[self choose:@"Choose the certificate's private key (PEM)" into:self.httpsKey startingIn:NSHomeDirectory()];
	[self httpsChanged];
}

// keepPausedChanged greys out keeping a pause across the app's restarts
// unless it's kept across llama-swap's: quitting and reopening the app
// restarts llama-swap too (TODO item 59). The second box keeps its tick.
- (void)keepPausedChanged:(id)sender {
	self.keepPausedApp.enabled = self.keepPaused.state == NSControlStateValueOn;
}

// notificationsChanged shows the hint only while it matters: the box ticked,
// and macOS blocking the app's notifications (TODO item 60).
- (void)notificationsChanged:(id)sender {
	self.notificationsHint.hidden = !(self.notificationsBlocked && self.notifications.state == NSControlStateValueOn);
	[self restartChanged:nil];
}

// restartChanged greys out Restart on update where Homebrew doesn't manage
// the app, and the notification after one unless it and Native
// notifications are both on (TODO item 65). Greyed boxes keep their ticks.
- (void)restartChanged:(id)sender {
	self.restartOnUpdate.enabled = self.homebrewManaged;
	self.notifyOnRestart.enabled = self.homebrewManaged && self.restartOnUpdate.state == NSControlStateValueOn &&
	                               self.notifications.state == NSControlStateValueOn;
}

// wiredChanged greys out the limit's field unless the box is ticked, and
// shows the warning that fits what's typed: outside the bounds (which Save
// refuses), or leaving macOS less than the suggestion does.
- (void)wiredChanged:(id)sender {
	BOOL on = self.wiredUsable && self.wiredBox.state == NSControlStateValueOn;
	self.wiredBox.enabled = self.wiredUsable;
	self.wiredField.enabled = on;
	NSString *text = [self.wiredField.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceCharacterSet];
	NSInteger gb = text.integerValue;
	BOOL number = text.length > 0 && [text rangeOfCharacterFromSet:NSCharacterSet.decimalDigitCharacterSet.invertedSet].location == NSNotFound;
	NSString *warning = @"";
	if (on && number && (gb < self.wiredMin || gb > self.wiredMax)) {
		warning = [NSString stringWithFormat:@"From %ld to %ld GB on this Mac: macOS always keeps at least %ld GB.",
		                                     (long)self.wiredMin, (long)self.wiredMax, (long)(self.wiredTotal - self.wiredMax)];
	} else if (on && number && gb > self.wiredSuggested) {
		warning = [NSString stringWithFormat:@"That leaves macOS %ld GB, less than the %ld GB suggested for a %ld GB Mac: "
		                                     @"with a big model loaded, the Mac may swap or stall.",
		                                     (long)(self.wiredTotal - gb), (long)(self.wiredTotal - self.wiredSuggested), (long)self.wiredTotal];
	} else if (on && !number) {
		warning = @"A whole number of GB.";
	}
	self.wiredWarning.stringValue = warning;
	self.wiredWarning.hidden = warning.length == 0;
}
// controlTextDidChange follows typing in the limit's field.
- (void)controlTextDidChange:(NSNotification *)n {
	if (n.object == self.wiredField) {
		[self wiredChanged:nil];
	} else if (n.object == self.sessionSecret || n.object == self.sessionSecretPlain) {
		[self signInChanged];
	} else if (n.object == self.listenHost || n.object == self.listenPort || n.object == self.httpsCert || n.object == self.httpsKey ||
	           n.object == self.httpsLink) {
		[self httpsChanged];
	}
}

// openHomebrewHelp opens the README's Homebrew instructions.
- (void)openHomebrewHelp:(id)sender {
	NSURL *url = [NSURL URLWithString:self.homebrewHelp];
	if (url != nil) {
		[NSWorkspace.sharedWorkspace openURL:url];
	}
}

// ownDirValue is the user's own folder, whichever folder the field shows.
- (NSString *)ownDirValue {
	return [self.lastMode isEqual:@"own"] ? self.configDir.stringValue : self.ownDir;
}
// choose opens a file panel (from dialogs.m) over the Preferences dialog,
// starting where the field's current path is, and puts the choice in field.
- (void)choose:(NSString *)title into:(NSTextField *)field startingIn:(NSString *)fallback {
	NSString *dir = field.stringValue.length > 0 ? field.stringValue.stringByExpandingTildeInPath.stringByDeletingLastPathComponent : fallback;
	char *path = lsl_choose_file(title.UTF8String, dir.UTF8String, 1, 0);
	if (path != NULL) {
		// "~/" for the home folder, as every path here is shown (item 62).
		field.stringValue = [NSString stringWithUTF8String:path].stringByAbbreviatingWithTildeInPath;
		free(path);
	}
}
// chooseLog takes an existing file, or a folder, where the log gets its
// default name: a log may not exist yet, and a Save panel would ask to
// replace one that does, though the app appends to it.
- (void)chooseLog:(NSString *)title into:(NSTextField *)field {
	NSString *current = field.stringValue.length > 0 ? field.stringValue : field.placeholderString;
	char *path = lsl_choose_file(title.UTF8String, current.stringByExpandingTildeInPath.stringByDeletingLastPathComponent.UTF8String, 1, 1);
	if (path == NULL) {
		return;
	}
	NSString *chosen = [NSString stringWithUTF8String:path];
	free(path);
	BOOL folder = NO;
	if ([NSFileManager.defaultManager fileExistsAtPath:chosen isDirectory:&folder] && folder) {
		chosen = [chosen stringByAppendingPathComponent:field.placeholderString.lastPathComponent];
	}
	field.stringValue = chosen.stringByAbbreviatingWithTildeInPath;
}
// llama-swap's own log only matters when its output goes there.
- (void)logModeChanged:(id)sender {
	BOOL own = [self.logMode.selectedItem.representedObject isEqual:@"file"];
	self.ownLog.enabled = own;
	self.chooseOwnLog.enabled = own;
}
// A text view types Tab as a tab character. In a form, Tab should move to
// the next field, as it does in the one-line fields; Option-Tab still types
// a tab, as usual on macOS.
- (BOOL)textView:(NSTextView *)textView doCommandBySelector:(SEL)command {
	if (command == @selector(insertTab:)) {
		[textView.window selectNextKeyView:textView];
		return YES;
	}
	if (command == @selector(insertBacktab:)) {
		[textView.window selectPreviousKeyView:textView];
		return YES;
	}
	return NO;
}

// selectedKey is the API Keys table's selected row, or nil.
- (NSMutableDictionary *)selectedKey {
	NSInteger row = self.keys.table.selectedRow;
	return row >= 0 && row < (NSInteger)self.keys.rows.count ? self.keys.rows[(NSUInteger)row] : nil;
}

// isAppKey reports whether row is the key the app uses, which keeps
// everything: it reads llama-swap's events and logs, and unloads and pauses.
- (BOOL)isAppKey:(NSDictionary *)row {
	NSString *chosen = self.appKey.selectedItem.representedObject;
	return chosen.length > 0 ? [row[@"name"] isEqual:chosen] : row == self.keys.rows.firstObject; // as Go's AppKey
}

// accessTextFor is the Access column's text for a key.
- (NSString *)accessTextFor:(NSDictionary *)row {
	if ([self isAppKey:row]) {
		return @"Everything (the app's)";
	}
	return [row[@"access"] isKindOfClass:[NSDictionary class]] ? @"Limited" : @"Everything";
}

// showAccess shows the selected key's access, and whether it can be
// changed: only with Require these keys, for llama-swap v281 or later, and
// never for the app's own key. The hint says why not, when it can't.
- (void)showAccess {
	NSMutableDictionary *key = [self selectedKey];
	BOOL required = [self.dirMode.selectedItem.representedObject isEqual:@"managed"] && self.manageKeys.state == NSControlStateValueOn;
	BOOL app = key != nil && [self isAppKey:key];
	BOOL usable = key != nil && required && self.llamaSwapVersion >= 281 && !app;
	NSDictionary *access = [key[@"access"] isKindOfClass:[NSDictionary class]] && !app ? key[@"access"] : nil;
	NSString *name = [key[@"name"] length] > 0 ? [self.keys.prefix stringByAppendingString:key[@"name"]] : nil;
	self.accessTitle.stringValue = name != nil ? [NSString stringWithFormat:@"What %@ may use", name] : @"What a key may use";
	self.accessAll.state = access == nil ? NSControlStateValueOn : NSControlStateValueOff;
	self.accessSome.state = access != nil ? NSControlStateValueOn : NSControlStateValueOff;
	self.accessOperator.state = [access[@"operator"] boolValue] ? NSControlStateValueOn : NSControlStateValueOff;
	self.accessInference.state = [access[@"inference"] boolValue] ? NSControlStateValueOn : NSControlStateValueOff;
	self.accessUpstream.state = [access[@"upstream"] boolValue] ? NSControlStateValueOn : NSControlStateValueOff;
	NSString *models = string(access, @"models");
	if (![self.accessModels.string isEqual:models]) {
		self.accessModels.string = models;
	}
	self.accessAll.enabled = self.accessSome.enabled = usable;
	BOOL some = usable && access != nil;
	self.accessOperator.enabled = self.accessInference.enabled = self.accessUpstream.enabled = some;
	// The models only matter for what reaches them.
	BOOL reaches = some && ([access[@"inference"] boolValue] || [access[@"upstream"] boolValue]);
	self.accessModels.editable = reaches;
	self.accessModels.textColor = reaches ? NSColor.labelColor : NSColor.secondaryLabelColor;
	// A label isn't greyed by turning it off, as a control is.
	self.accessModelsLabel.textColor = reaches ? NSColor.labelColor : NSColor.disabledControlTextColor;

	NSString *hint = @"";
	if (key == nil) {
		hint = self.keys.rows.count > 0 ? @"Select a key to see what it may use." : @"";
	} else if (!required) {
		hint = @"A key can be limited while the app requires the keys: Require these keys in llama-swap, above.";
	} else if (self.llamaSwapVersion == 0) {
		hint = @"The app can't tell llama-swap's version, so keys can't be limited: that takes v281 or later. "
		       @"Until then, a key that's limited isn't given to llama-swap at all.";
	} else if (self.llamaSwapVersion < 281) {
		hint = [NSString stringWithFormat:@"Limiting a key takes llama-swap v281 or later; this one is v%ld. "
		                                  @"Until then, a key that's limited isn't given to llama-swap at all.",
		                                  (long)self.llamaSwapVersion];
	} else if (app) {
		hint = @"The app's own key keeps everything: it reads llama-swap's events and logs, and unloads and pauses models.";
	} else if (self.llamaSwapVersion < 282 && [self anyLimited]) {
		hint = @"llama-swap v281 can't read hashed keys, so with a key limited, the keys go in a file as they are, which only you "
		       @"can read. v282 and later get only their hashes.";
	}
	self.accessHint.stringValue = hint;
	self.accessHint.hidden = hint.length == 0;
}

// anyLimited reports whether a key other than the app's has less than
// everything.
- (BOOL)anyLimited {
	for (NSDictionary *row in self.keys.rows) {
		if ([row[@"access"] isKindOfClass:[NSDictionary class]] && ![self isAppKey:row]) {
			return YES;
		}
	}
	return NO;
}

// accessChanged records a change to the selected key's access in its row.
// Back to everything, its limits are put aside, and come back if it's
// limited again before Save.
- (void)accessChanged:(id)sender {
	NSMutableDictionary *key = [self selectedKey];
	if (key == nil) {
		return;
	}
	if (sender == self.accessAll) {
		if (key[@"access"] != nil) {
			key[@"stash"] = key[@"access"];
			[key removeObjectForKey:@"access"];
		}
	} else if (sender == self.accessSome) {
		if (key[@"access"] == nil) {
			// The usual limit to start from: the models, through the API.
			key[@"access"] = key[@"stash"] ?: [@{@"operator" : @NO, @"inference" : @YES, @"upstream" : @NO, @"models" : @"**"} mutableCopy];
		}
	} else {
		NSMutableDictionary *a = key[@"access"];
		if (![a isKindOfClass:[NSMutableDictionary class]]) {
			return;
		}
		// @YES and @NO: a boxed comparison becomes JSON 1 or 0.
		a[@"operator"] = self.accessOperator.state == NSControlStateValueOn ? @YES : @NO;
		a[@"inference"] = self.accessInference.state == NSControlStateValueOn ? @YES : @NO;
		a[@"upstream"] = self.accessUpstream.state == NSControlStateValueOn ? @YES : @NO;
	}
	[self.keys refreshAccess];
	[self showAccess];
}

// textDidChange keeps the models typed for the selected key in its row.
- (void)textDidChange:(NSNotification *)n {
	if (n.object != self.accessModels) {
		return;
	}
	NSMutableDictionary *a = [self selectedKey][@"access"];
	if ([a isKindOfClass:[NSMutableDictionary class]]) {
		a[@"models"] = [self.accessModels.string copy];
	}
}

// keysChanged follows Require these keys and the key the app uses, which
// decide what the access can be.
- (void)keysChanged:(id)sender {
	[self.keys refreshAccess];
	[self showAccess];
	[self signInChanged]; // its hint says whether llama-swap asks for a key
}

// signInChanged enables the Sign-In tab (TODO item 97): it needs the
// managed folder, where the app writes llama-swap's ui.session, and a
// llama-swap that has it (or one whose version isn't known); the secret
// needs Keep browsers signed in too. The hint says which is missing, or
// else where the settings go, and that browsers sign in only while
// llama-swap requires a key.
- (void)signInChanged {
	BOOL managed = [self.dirMode.selectedItem.representedObject isEqual:@"managed"];
	BOOL old = self.llamaSwapVersion > 0 && self.llamaSwapVersion < self.sessionVersion;
	BOOL on = managed && !old;
	[self.sessionIdle setEnabled:on];
	[self.sessionLife setEnabled:on];
	for (NSTextField *l in self.sessionLabels) {
		l.textColor = on ? NSColor.labelColor : NSColor.disabledControlTextColor; // a label doesn't grey itself
	}
	self.sessionKeep.enabled = on;
	BOOL keep = on && self.sessionKeep.state == NSControlStateValueOn;
	self.sessionSecretLabel.textColor = keep ? NSColor.labelColor : NSColor.disabledControlTextColor;
	self.sessionSecret.enabled = self.sessionSecretPlain.enabled = keep;
	self.sessionGenerate.enabled = self.sessionShow.enabled = keep;
	self.sessionCopy.enabled = keep && [self sessionSecretValue].length > 0;
	BOOL keysRequired = self.manageKeys.state == NSControlStateValueOn && self.keys.rows.count > 0;
	if (old) {
		self.sessionHint.stringValue = [NSString stringWithFormat:@"Needs llama-swap v%ld or later; this one is v%ld.",
		                                                          (long)self.sessionVersion, (long)self.llamaSwapVersion];
	} else if (!managed) {
		self.sessionHint.stringValue = @"Needs Config folder: Managed by the app, on the General tab. Until then, llama-swap "
		                               @"uses its own config's ui.session, or its defaults: 7 days unused, 30 days in all, and "
		                               @"signed out when it restarts.";
	} else {
		self.sessionHint.stringValue = [@"The app writes these to llama-swap's ui.session, in its managed config folder; one set "
		                                @"differently in your own config stops llama-swap from loading."
			stringByAppendingString:keysRequired ? @""
		                                         : @" llama-swap asks browsers to sign in only while it requires an API key: "
		                                           @"Require these keys, on the API Keys tab, or keys in your own config."];
	}
}

// sessionSecretValue is the secret as typed, in whichever field shows.
- (NSString *)sessionSecretValue {
	return self.sessionSecretPlain.hidden ? self.sessionSecret.stringValue : self.sessionSecretPlain.stringValue;
}

- (void)setSessionSecretValue:(NSString *)value {
	self.sessionSecret.stringValue = value;
	self.sessionSecretPlain.stringValue = value;
}

// lifetimeChanged keeps a session's whole life no shorter than its idle
// timeout, as llama-swap requires: moving one past the other pushes the
// other along.
- (void)lifetimeChanged:(LSLLifetime *)moved {
	NSInteger idle = self.sessionIdle.current, life = self.sessionLife.current;
	if (idle > 0 && life > 0 && life < idle) {
		if (moved == self.sessionIdle) {
			[self.sessionLife setTo:idle];
		} else {
			[self.sessionIdle setTo:life];
		}
	}
}

// keepSignInChanged follows Keep browsers signed in: ticked without a
// secret, it makes one.
- (void)keepSignInChanged:(id)sender {
	if (self.sessionKeep.state == NSControlStateValueOn && [self sessionSecretValue].length == 0) {
		[self setSessionSecretValue:newSessionSecret()];
	}
	[self signInChanged];
}

- (void)generateSessionSecret:(id)sender {
	[self setSessionSecretValue:newSessionSecret()];
	[self signInChanged];
}

// showSessionSecret swaps the dotted field for the plain one, or back.
- (void)showSessionSecret:(id)sender {
	NSString *value = [self sessionSecretValue];
	BOOL show = self.sessionSecretPlain.hidden;
	[self.sessionSecret.window makeFirstResponder:nil]; // finish an edit in the one being hidden
	[self setSessionSecretValue:value];
	self.sessionSecretPlain.hidden = !show;
	self.sessionSecret.hidden = show;
	self.sessionShow.title = show ? @"Hide" : @"Show";
}

// copySessionSecret puts the secret on the clipboard for a while, as the
// API Keys tab's Copy does (clipboard.m).
- (void)copySessionSecret:(id)sender {
	[self.sessionSecret.window makeFirstResponder:nil];
	NSString *value = [self sessionSecretValue];
	if (value.length == 0) {
		NSBeep();
		return;
	}
	lsl_copy_secret(value, self.clearAfter ? self.clearAfter() : 90);
}

// refreshAppKey lists the named keys in the "app uses" popup, keeping the
// choice if that key is still there.
- (void)refreshAppKey {
	NSString *chosen = self.appKey.selectedItem.representedObject;
	[self.appKey removeAllItems];
	for (NSDictionary *key in self.keys.rows) {
		NSString *name = key[@"name"];
		NSString *title = [self.keys.prefix stringByAppendingString:name];
		if (name.length == 0 || [self.appKey itemWithTitle:title] != nil) {
			continue;
		}
		[self.appKey addItemWithTitle:title];
		self.appKey.lastItem.representedObject = name;
	}
	if (chosen != nil) {
		NSInteger i = [self.appKey indexOfItemWithRepresentedObject:chosen];
		if (i >= 0) {
			[self.appKey selectItemAtIndex:i];
		}
	}
	self.appKey.enabled = self.appKey.numberOfItems > 0;
}
@end

static NSString *string(NSDictionary *d, NSString *key) {
	id v = d[key];
	return [v isKindOfClass:[NSString class]] ? v : @"";
}

static NSTextField *label(NSString *text) {
	return [NSTextField labelWithString:text];
}

// hint is the small grey text under a field, for what should be seen
// without asking: warnings, and text that changes with the settings. It
// wraps at the fields' width rather than widening the dialog.
static NSTextField *hint(NSString *text) {
	NSTextField *l = [NSTextField wrappingLabelWithString:text];
	l.font = [NSFont systemFontOfSize:NSFont.smallSystemFontSize];
	l.textColor = NSColor.secondaryLabelColor;
	l.preferredMaxLayoutWidth = 420;
	return l;
}

// explain gives views a tooltip, for an explanation of what a field is
// for, which would otherwise take room under it every time the dialog
// opens (TODO item 48). Give it to the field and its label.
static void explain(NSString *tip, NSArray<NSView *> *views) {
	for (NSView *v in views) {
		v.toolTip = tip;
	}
}

static NSTextField *field(NSString *value, NSString *placeholder, CGFloat width) {
	NSTextField *f = [NSTextField textFieldWithString:value];
	f.placeholderString = placeholder;
	[f.widthAnchor constraintEqualToConstant:width].active = YES;
	return f;
}

// minWidth gives v a width of w that a tab may stretch: at least w, and w
// unless something wider asks (see stretched).
static void minWidth(NSView *v, CGFloat w) {
	[v.widthAnchor constraintGreaterThanOrEqualToConstant:w].active = YES;
	NSLayoutConstraint *natural = [v.widthAnchor constraintEqualToConstant:w];
	natural.priority = NSLayoutPriorityDefaultLow;
	natural.active = YES;
}

// stretched makes views as wide as stack, on a tab that fills the dialog's
// width (see padded): the dialog is as wide as its widest tab, and a list
// on a narrower one would otherwise leave an empty band beside it.
static void stretched(NSStackView *stack, NSArray<NSView *> *views) {
	for (NSView *v in views) {
		[v.widthAnchor constraintEqualToAnchor:stack.widthAnchor].active = YES;
	}
}

// area is a multi-line field, for one entry per line (the Security tab's
// origins). It uses a fixed-width font, and turns off smart quotes and
// dashes, so what's typed is exactly what llama-swap gets. The controller
// handles its Tab key.
static NSScrollView *area(NSString *value, LSLPrefsController *controller, NSTextView **text) {
	NSScrollView *scroll = [NSTextView scrollableTextView];
	scroll.borderType = NSBezelBorder;
	minWidth(scroll, 420);
	[scroll.heightAnchor constraintEqualToConstant:64].active = YES;
	NSTextView *t = scroll.documentView;
	t.string = value;
	t.font = [NSFont userFixedPitchFontOfSize:NSFont.smallSystemFontSize];
	t.automaticQuoteSubstitutionEnabled = NO;
	t.automaticDashSubstitutionEnabled = NO;
	t.automaticTextReplacementEnabled = NO;
	t.automaticSpellingCorrectionEnabled = NO;
	t.delegate = controller;
	*text = t;
	return scroll;
}

static NSButton *checkbox(NSString *title, id value) {
	NSButton *b = [NSButton checkboxWithTitle:title target:nil action:nil];
	b.state = [value boolValue] ? NSControlStateValueOn : NSControlStateValueOff;
	return b;
}

// row lays views out side by side.
static NSStackView *row(NSArray<NSView *> *views) {
	NSStackView *s = [NSStackView stackViewWithViews:views];
	s.spacing = 8;
	return s;
}

// column stacks views, lined up on the left.
static NSStackView *column(NSArray<NSView *> *views) {
	NSStackView *s = [NSStackView stackViewWithViews:views];
	s.orientation = NSUserInterfaceLayoutOrientationVertical;
	s.alignment = NSLayoutAttributeLeading;
	s.spacing = 6;
	return s;
}

// grid lines up labels and fields in two columns, labels on the right.
static NSGridView *grid(NSArray<NSArray<NSView *> *> *rows) {
	NSGridView *g = [NSGridView gridViewWithViews:rows];
	g.rowSpacing = 6;
	g.columnSpacing = 8;
	g.rowAlignment = NSGridRowAlignmentFirstBaseline;
	[g columnAtIndex:0].xPlacement = NSGridCellPlacementTrailing;
	return g;
}

// hugLabels keeps a grid's label column as wide as its widest label. A
// grid in a stack as wide as its tab is stretched to that width, and gives
// some of it to the label column, which then pushes its labels right.
static void hugLabels(NSGridView *g) {
	NSGridColumn *labels = [g columnAtIndex:0];
	CGFloat w = 0;
	for (NSInteger i = 0; i < labels.numberOfCells; i++) {
		NSView *v = [labels cellAtIndex:i].contentView;
		if (v != NSGridCell.emptyContentView) {
			// As the grid measures it: a text field's alignment rect, its
			// text, is narrower than its frame.
			NSRect frame = {NSZeroPoint, v.fittingSize};
			w = MAX(w, [v alignmentRectForFrame:frame].size.width);
		}
	}
	labels.width = ceil(w);
}

// smallButton is a borderless icon button, like the + and − under lists in
// System Settings.
static NSButton *smallButton(NSString *image, NSString *description, id target, SEL action) {
	NSButton *b = [NSButton buttonWithImage:[NSImage imageNamed:image] target:target action:action];
	b.bezelStyle = NSBezelStyleSmallSquare;
	b.accessibilityLabel = description;
	return b;
}

// tableHeight is every table's height in the dialog: its header (28
// points), four 24-point rows and the border (2), so each shows four rows
// whole (TODO item 52).
static const CGFloat tableHeight = 28 + 4 * 24 + 2;

// secretTable is t's table in a scroll view at least width wide, with +
// and −, Generate (for keys), and Show and Copy (unless it's plain) under
// it.
static NSView *secretTable(LSLSecretTable *t, NSString *nameTitle, NSString *valueTitle, CGFloat width) {
	NSTableView *table = [[LSLTableView alloc] init];
	NSTableColumn *name = [[NSTableColumn alloc] initWithIdentifier:@"name"];
	name.title = nameTitle;
	name.width = round(width * 0.35);
	NSTableColumn *value = [[NSTableColumn alloc] initWithIdentifier:@"value"];
	value.title = valueTitle;
	value.width = width - name.width;
	[table addTableColumn:name];
	[table addTableColumn:value];
	if (t.hasAccess) {
		NSTableColumn *access = [[NSTableColumn alloc] initWithIdentifier:@"access"];
		access.title = @"Access";
		access.width = round(width * 0.3);
		value.width -= access.width;
		[table addTableColumn:access];
	}
	table.dataSource = t;
	table.delegate = t;
	table.usesAlternatingRowBackgroundColors = YES;
	table.columnAutoresizingStyle = NSTableViewLastColumnOnlyAutoresizingStyle;
	t.table = table;
	NSScrollView *scroll = [[NSScrollView alloc] init];
	scroll.documentView = table;
	scroll.hasVerticalScroller = YES;
	scroll.borderType = NSBezelBorder;
	minWidth(scroll, width);
	[scroll.heightAnchor constraintEqualToConstant:tableHeight].active = YES;

	t.remover = smallButton(NSImageNameRemoveTemplate, @"Remove the selected row", t, @selector(removeRow:));
	NSMutableArray *buttons = [@[ smallButton(NSImageNameAddTemplate, @"Add", t, @selector(addRow:)), t.remover ] mutableCopy];
	if (t.generates) {
		t.generator = [NSButton buttonWithTitle:@"Generate" target:t action:@selector(generate:)];
		[buttons addObject:t.generator];
	}
	if (!t.plain) {
		t.show = [NSButton buttonWithTitle:@"Show" target:t action:@selector(showValue:)];
		t.copier = [NSButton buttonWithTitle:@"Copy" target:t action:@selector(putOnClipboard:)];
		[buttons addObjectsFromArray:@[ t.show, t.copier ]];
	}
	[t updateButtons]; // greyed out until a row is selected
	NSStackView *v = column(@[ scroll, row(buttons) ]);
	stretched(v, @[ scroll ]);
	return v;
}

// underTitle puts box, a checkbox that depends on the one above it, under
// that one's title, as macOS indents a setting that needs another.
static NSView *underTitle(NSView *box, NSButton *above) {
	NSSize size = above.intrinsicContentSize;
	NSRect title = [above.cell titleRectForBounds:NSMakeRect(0, 0, size.width, size.height)];
	NSView *v = [[NSView alloc] init];
	box.translatesAutoresizingMaskIntoConstraints = NO;
	[v addSubview:box];
	[NSLayoutConstraint activateConstraints:@[
		// Both placed by their alignment rects, as in a stack.
		[box.leadingAnchor constraintEqualToAnchor:v.leadingAnchor constant:NSMinX(title) - above.alignmentRectInsets.left],
		[box.trailingAnchor constraintEqualToAnchor:v.trailingAnchor],
		[box.topAnchor constraintEqualToAnchor:v.topAnchor],
		[box.bottomAnchor constraintEqualToAnchor:v.bottomAnchor],
	]];
	return v;
}

// padded puts view in a container with a margin, pinned to its top left,
// so a tab shows it there rather than stretched to the tab's size; with
// wide, it's as wide as the tab, so lists on it can fill it (stretched).
static NSView *padded(NSView *view, BOOL wide) {
	NSView *box = [[NSView alloc] init];
	view.translatesAutoresizingMaskIntoConstraints = NO;
	[box addSubview:view];
	[NSLayoutConstraint activateConstraints:@[
		[view.leadingAnchor constraintEqualToAnchor:box.leadingAnchor constant:16],
		[view.topAnchor constraintEqualToAnchor:box.topAnchor constant:16],
		wide ? [box.trailingAnchor constraintEqualToAnchor:view.trailingAnchor constant:16]
		     : [box.trailingAnchor constraintGreaterThanOrEqualToAnchor:view.trailingAnchor constant:16],
		[box.bottomAnchor constraintGreaterThanOrEqualToAnchor:view.bottomAnchor constant:16],
	]];
	return box;
}

static NSTabViewItem *tab(NSString *identifier, NSString *title, NSView *view, BOOL wide) {
	NSTabViewItem *item = [[NSTabViewItem alloc] initWithIdentifier:identifier];
	item.label = title;
	item.view = padded(view, wide);
	return item;
}

// sentenceCase capitalizes a message's first letter: Go's errors start in
// lower case, to go inside other sentences.
static NSString *sentenceCase(NSString *s) {
	return s.length == 0 ? s : [[s substringToIndex:1].uppercaseString stringByAppendingString:[s substringFromIndex:1]];
}


// customTip explains the models list's "custom".
static NSString *const customTip = @"Custom: added by hand with Add. Fetch Models removes models the peer no longer "
                                   @"lists, but never a custom one; untick it to remove it.";

// nameSome names up to three of names, then how many more.
static NSString *nameSome(NSArray<NSString *> *names) {
	if (names.count <= 3) {
		return [names componentsJoinedByString:@", "];
	}
	return [NSString stringWithFormat:@"%@ and %lu more", [[names subarrayWithRange:NSMakeRange(0, 3)] componentsJoinedByString:@", "],
	                                  (unsigned long)(names.count - 3)];
}

static void sortModels(NSMutableArray<NSMutableDictionary *> *models) {
	[models sortUsingComparator:^NSComparisonResult(NSDictionary *a, NSDictionary *b) {
		return [a[@"id"] caseInsensitiveCompare:b[@"id"]];
	}];
}

// describeMinutes is a lifetime in words, as prefs.DescribeMinutes says
// it: days, hours or minutes, whichever divides it.
static NSString *describeMinutes(NSInteger m) {
	NSInteger n = m;
	NSString *unit = @"minute";
	if (m % (24 * 60) == 0) {
		n = m / (24 * 60);
		unit = @"day";
	} else if (m % 60 == 0) {
		n = m / 60;
		unit = @"hour";
	}
	return n == 1 ? [NSString stringWithFormat:@"1 %@", unit] : [NSString stringWithFormat:@"%ld %@s", (long)n, unit];
}

@implementation LSLLifetime
- (instancetype)initWithStops:(NSArray<NSNumber *> *)stops minutes:(NSInteger)minutes otherwise:(NSInteger)fallback {
	self = [super init];
	self.stops = stops.count > 0 ? stops : @[ @(fallback) ];
	self.slider = [NSSlider sliderWithValue:0 minValue:0 maxValue:(double)(self.stops.count - 1) target:self action:@selector(slid:)];
	self.slider.numberOfTickMarks = (NSInteger)self.stops.count;
	self.slider.allowsTickMarkValuesOnly = YES;
	[self.slider.widthAnchor constraintEqualToConstant:220].active = YES;
	self.value = label(@"");
	// As wide as the longest stop's value, so the box beside it stays put;
	// wider for a longer one set by hand.
	[self.value.widthAnchor constraintGreaterThanOrEqualToConstant:[label(@"15 minutes") fittingSize].width].active = YES;
	self.never = [NSButton checkboxWithTitle:@"Never" target:self action:@selector(neverToggled:)];
	self.never.state = minutes == 0 ? NSControlStateValueOn : NSControlStateValueOff;
	[self setTo:minutes == 0 ? fallback : minutes];
	return self;
}

- (NSInteger)current {
	return self.never.state == NSControlStateValueOn ? 0 : self.minutes;
}

// setTo shows minutes, with the slider at the stop nearest it (by ratio).
// Never stays as it is.
- (void)setTo:(NSInteger)minutes {
	self.minutes = minutes;
	NSUInteger best = 0;
	double bestDistance = INFINITY;
	for (NSUInteger i = 0; i < self.stops.count; i++) {
		double d = fabs(log((double)self.stops[i].integerValue / (double)MAX(minutes, 1)));
		if (d < bestDistance) {
			best = i;
			bestDistance = d;
		}
	}
	self.slider.doubleValue = (double)best;
	[self show];
}

- (void)show {
	self.value.stringValue = self.never.state == NSControlStateValueOn ? @"" : describeMinutes(self.minutes);
	self.slider.enabled = self.never.enabled && self.never.state == NSControlStateValueOff;
	self.value.textColor = self.slider.enabled ? NSColor.labelColor : NSColor.disabledControlTextColor;
}

- (void)setEnabled:(BOOL)on {
	self.never.enabled = on;
	[self show];
}

- (void)slid:(id)sender {
	NSInteger i = (NSInteger)llround(self.slider.doubleValue);
	self.minutes = self.stops[(NSUInteger)MAX(0, MIN(i, (NSInteger)self.stops.count - 1))].integerValue;
	[self show];
	if (self.changed) {
		self.changed(self);
	}
}

- (void)neverToggled:(id)sender {
	[self show];
	if (self.changed) {
		self.changed(self);
	}
}
@end

@implementation LSLPeers
- (instancetype)initWithRows:(id)rows {
	self = [super init];
	self.peers = [NSMutableArray array];
	self.shown = [NSMutableArray array];
	if ([rows isKindOfClass:[NSArray class]]) {
		for (id r in rows) {
			if (![r isKindOfClass:[NSDictionary class]]) {
				continue;
			}
			// Each model is {id, on, custom}: custom ones were added by
			// hand, and Fetch Models leaves them alone (TODO item 88).
			NSMutableArray *models = [NSMutableArray array];
			for (NSString *list in @[ @"models", @"customModels" ]) {
				id ids = r[list];
				if (![ids isKindOfClass:[NSArray class]]) {
					continue;
				}
				for (id m in ids) {
					if ([m isKindOfClass:[NSString class]]) {
						[models addObject:[@{@"id" : m, @"on" : @YES, @"custom" : [list isEqual:@"customModels"] ? @YES : @NO} mutableCopy]];
					}
				}
			}
			sortModels(models);
			[self.peers addObject:[@{
				@"name" : string(r, @"name"),
				@"url" : string(r, @"url"),
				@"key" : string(r, @"keyVariable"),
				@"models" : models,
				@"responseHeader" : string(r, @"responseHeader"),
				@"connect" : string(r, @"connect"),
				@"keepalive" : string(r, @"keepalive"),
				@"disabled" : [r[@"disabled"] boolValue] ? @YES : @NO,
			} mutableCopy]];
		}
	}
	return self;
}

- (NSMutableDictionary *)selected {
	NSInteger row = self.table.selectedRow;
	return row >= 0 && row < (NSInteger)self.peers.count ? self.peers[(NSUInteger)row] : nil;
}

- (NSInteger)numberOfRowsInTableView:(NSTableView *)tableView {
	return (NSInteger)(tableView == self.table ? self.peers.count : self.shown.count);
}

- (NSView *)tableView:(NSTableView *)tableView viewForTableColumn:(NSTableColumn *)column row:(NSInteger)row {
	if (tableView == self.table) {
		NSDictionary *peer = self.peers[(NSUInteger)row];
		BOOL off = [peer[@"disabled"] boolValue];
		if ([column.identifier isEqual:@"on"]) {
			NSButton *b = [NSButton checkboxWithTitle:@"" target:self action:@selector(peerToggled:)];
			b.state = off ? NSControlStateValueOff : NSControlStateValueOn;
			b.enabled = self.managed;
			b.toolTip = @"Untick to turn the peer off without removing it";
			b.accessibilityLabel = @"Use this peer";
			return b;
		}
		BOOL name = [column.identifier isEqual:@"name"];
		NSTextField *f = [NSTextField textFieldWithString:peer[name ? @"name" : @"url"]];
		f.textColor = off ? NSColor.secondaryLabelColor : NSColor.controlTextColor;
		f.placeholderString = name ? @"studio" : @"http://192.168.1.20:8080";
		f.bordered = NO;
		f.drawsBackground = NO;
		// Each cell is a field of its own, which disabling the table
		// doesn't reach: it's editable only while the tab is usable.
		f.editable = self.managed;
		f.selectable = self.managed;
		f.target = self;
		f.action = name ? @selector(nameEdited:) : @selector(urlEdited:);
		f.delegate = self; // for Tab (control:textView:doCommandBySelector:)
		f.cell.sendsActionOnEndEditing = YES;
		f.cell.scrollable = YES;
		return tableCell(f, nil);
	}
	NSMutableDictionary *m = self.shown[(NSUInteger)row];
	if ([column.identifier isEqual:@"on"]) {
		NSButton *b = [NSButton checkboxWithTitle:@"" target:self action:@selector(toggled:)];
		b.state = [m[@"on"] boolValue] ? NSControlStateValueOn : NSControlStateValueOff;
		b.enabled = self.managed;
		return b;
	}
	if ([column.identifier isEqual:@"origin"]) {
		// Only the exception is marked: the models added by hand.
		BOOL custom = [m[@"custom"] boolValue];
		NSTextField *l = [NSTextField labelWithString:custom ? @"custom" : @""];
		l.alignment = NSTextAlignmentRight;
		l.textColor = NSColor.secondaryLabelColor;
		l.toolTip = custom ? customTip : nil;
		return tableCell(l, nil);
	}
	NSTextField *l = [NSTextField labelWithString:m[@"id"]];
	l.lineBreakMode = NSLineBreakByTruncatingMiddle;
	l.toolTip = m[@"id"]; // the whole ID, when it's cut short
	return tableCell(l, nil);
}

- (void)nameEdited:(NSTextField *)sender {
	NSInteger row = [self.table rowForView:sender];
	if (row >= 0 && row < (NSInteger)self.peers.count) {
		self.peers[(NSUInteger)row][@"name"] = [sender.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceCharacterSet];
	}
}

- (void)urlEdited:(NSTextField *)sender {
	NSInteger row = [self.table rowForView:sender];
	if (row >= 0 && row < (NSInteger)self.peers.count) {
		self.peers[(NSUInteger)row][@"url"] = [sender.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceCharacterSet];
	}
}

// peerToggled turns a peer on or off. One that's off keeps everything, but
// isn't written to llama-swap's config; its name and URL are greyed, where
// they are rather than replaced (see enable).
- (void)peerToggled:(NSButton *)sender {
	NSInteger row = [self.table rowForView:sender];
	if (row < 0 || row >= (NSInteger)self.peers.count) {
		return;
	}
	BOOL off = sender.state != NSControlStateValueOn;
	self.peers[(NSUInteger)row][@"disabled"] = off ? @YES : @NO;
	for (NSInteger col = 0; col < self.table.numberOfColumns; col++) {
		fieldOf([self.table viewAtColumn:col row:row makeIfNecessary:NO]).textColor =
			off ? NSColor.secondaryLabelColor : NSColor.controlTextColor;
	}
}

// A timeout being typed belongs to the peer selected now: the edit is
// finished, and kept with that peer, before the selection moves.
- (BOOL)selectionShouldChangeInTableView:(NSTableView *)tableView {
	if (tableView == self.table) {
		[tableView.window makeFirstResponder:nil];
	}
	return YES;
}

- (void)tableViewSelectionDidChange:(NSNotification *)notification {
	if (notification.object == self.table) {
		[self showSelected];
	}
}

// say puts a message under the Models row, with all of it in the tooltip
// in case two lines cut it short.
- (void)say:(NSString *)message {
	self.status.stringValue = message;
	self.status.toolTip = message.length > 0 ? message : nil;
}

// showSelected shows the selected peer's key and models.
- (void)showSelected {
	self.filter.stringValue = @"";
	[self say:@""];
	NSDictionary *peer = self.selected;
	self.responseHeader.stringValue = peer[@"responseHeader"] ?: @"";
	self.connect.stringValue = peer[@"connect"] ?: @"";
	self.keepalive.stringValue = peer[@"keepalive"] ?: @"";
	[self refreshKeys];
	[self applyFilter];
	[self enable];
}

- (void)enable {
	for (NSControl *c in self.all) {
		c.enabled = self.managed;
	}
	BOOL detail = self.managed && self.selected != nil;
	for (NSControl *c in self.detail) {
		c.enabled = detail;
	}
	// The cells follow too: the peers' names and URLs, and both tables'
	// checkboxes.
	// The cells on screen are changed where they are, not replaced: a
	// replaced cell may still be in the window's Tab order, which AppKit
	// then loses track of, and closing the window crashed. Cells made
	// later get the state from tableView:viewForTableColumn:row:.
	for (NSTableView *t in @[ self.table, self.list ]) {
		for (NSInteger row = 0; row < t.numberOfRows; row++) {
			for (NSInteger col = 0; col < t.numberOfColumns; col++) {
				NSView *v = [t viewAtColumn:col row:row makeIfNecessary:NO];
				NSTextField *f = fieldOf(v);
				if (t == self.table && f != nil) {
					f.editable = self.managed;
					f.selectable = self.managed;
				} else if ([v isKindOfClass:[NSButton class]]) {
					((NSButton *)v).enabled = self.managed;
				}
			}
		}
	}
}

- (void)setManaged:(BOOL)managed {
	_managed = managed;
	self.managedHint.stringValue = managed
		? @"The app writes these to llama-swap's peers, in its managed config folder. Keep each peer in one place: "
		  @"a peer also in your own config stops llama-swap from loading."
		: @"Needs Config folder: Managed by the app, on the General tab. Until then these aren't used; "
		  @"peers in llama-swap's own config work as before.";
	[self enable];
}

// refreshKeys lists None and the secret variables in the key menu, and
// selects the selected peer's. A key that's no longer a secret variable
// stays, marked, so Save can say what's wrong.
- (void)refreshKeys {
	NSString *current = self.selected[@"key"] ?: @"";
	[self.key removeAllItems];
	[self.key addItemWithTitle:@"None"];
	self.key.lastItem.representedObject = @"";
	for (NSDictionary *v in self.vars.rows) {
		NSString *name = v[@"name"];
		if (name.length > 0 && [self.key indexOfItemWithRepresentedObject:name] < 0) {
			[self.key addItemWithTitle:name];
			self.key.lastItem.representedObject = name;
		}
	}
	if (current.length > 0 && [self.key indexOfItemWithRepresentedObject:current] < 0) {
		[self.key addItemWithTitle:[current stringByAppendingString:@" (not a secret variable)"]];
		self.key.lastItem.representedObject = current;
	}
	[self.key selectItemAtIndex:[self.key indexOfItemWithRepresentedObject:current]];
}

// timeoutEdited keeps a timeout field's text with the selected peer; Go
// checks it at Save.
- (void)timeoutEdited:(NSTextField *)sender {
	NSString *key = sender == self.responseHeader ? @"responseHeader" : sender == self.connect ? @"connect" : @"keepalive";
	self.selected[key] = [sender.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceCharacterSet];
}

- (void)keyChanged:(id)sender {
	self.selected[@"key"] = self.key.selectedItem.representedObject ?: @"";
}

- (void)filterChanged:(id)sender {
	[self applyFilter];
}

// applyFilter shows the selected peer's models whose IDs contain the
// filter's text.
- (void)applyFilter {
	NSString *text = self.filter.stringValue;
	[self.shown removeAllObjects];
	for (NSMutableDictionary *m in self.selected[@"models"]) {
		if (text.length == 0 || [m[@"id"] localizedCaseInsensitiveContainsString:text]) {
			[self.shown addObject:m];
		}
	}
	[self.list reloadData];
	[self updateCount];
}

- (void)updateCount {
	NSArray *models = self.selected[@"models"];
	NSUInteger on = 0;
	for (NSDictionary *m in models) {
		on += [m[@"on"] boolValue] ? 1 : 0;
	}
	self.count.stringValue = models.count == 0 ? @""
		: self.filter.stringValue.length > 0
		? [NSString stringWithFormat:@"%lu of %lu ticked, %lu shown", (unsigned long)on, (unsigned long)models.count, (unsigned long)self.shown.count]
		: [NSString stringWithFormat:@"%lu of %lu ticked", (unsigned long)on, (unsigned long)models.count];
}

- (void)toggled:(NSButton *)sender {
	NSInteger row = [self.list rowForView:sender];
	if (row >= 0 && row < (NSInteger)self.shown.count) {
		self.shown[(NSUInteger)row][@"on"] = sender.state == NSControlStateValueOn ? @YES : @NO;
		[self updateCount];
	}
}

- (void)tickShown:(id)sender {
	[self markShown:YES];
}
- (void)untickShown:(id)sender {
	[self markShown:NO];
}
- (void)markShown:(BOOL)on {
	for (NSMutableDictionary *m in self.shown) {
		m[@"on"] = on ? @YES : @NO;
	}
	[self.list reloadData];
	[self updateCount];
}

// addModel adds, ticked, a model the peer doesn't list, typed by hand: a
// custom one, which Fetch Models leaves alone. One it lists is just ticked.
- (void)addModel:(id)sender {
	NSMutableDictionary *peer = self.selected;
	NSString *id_ = [self.addField.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceCharacterSet];
	if (peer == nil || id_.length == 0) {
		return;
	}
	NSMutableArray *models = peer[@"models"];
	NSMutableDictionary *found = nil;
	for (NSMutableDictionary *m in models) {
		if ([m[@"id"] isEqual:id_]) {
			found = m;
		}
	}
	if (found != nil) {
		found[@"on"] = @YES;
	} else {
		[models addObject:[@{@"id" : id_, @"on" : @YES, @"custom" : @YES} mutableCopy]];
		sortModels(models);
	}
	self.addField.stringValue = @"";
	[self applyFilter];
}

// Return in the filter or the add field would otherwise press Save.
- (BOOL)control:(NSControl *)control textView:(NSTextView *)textView doCommandBySelector:(SEL)command {
	if ([control isDescendantOf:self.table]) {
		return tabAcross(self.table, control, command); // a peer's name or URL
	}
	if (command != @selector(insertNewline:)) {
		return NO;
	}
	if (control == self.addField) {
		[self addModel:nil];
	}
	return control == self.addField || control == self.filter;
}

// fetch asks the peer for its models, with the selected key's value as it
// stands in the Secrets table, so a key added a moment ago works before
// Save. New models arrive unticked; ticks already made stay; models it no
// longer lists go, ticked or not, except those added by hand (fetched:).
- (void)fetch:(id)sender {
	NSMutableDictionary *peer = self.selected;
	if (peer == nil) {
		return;
	}
	[self.table.window makeFirstResponder:nil]; // finish an edit of the URL first
	NSString *url = peer[@"url"], *keyName = peer[@"key"], *key = @"";
	for (NSDictionary *v in self.vars.rows) {
		if (keyName.length > 0 && [v[@"name"] isEqual:keyName]) {
			key = v[@"value"];
		}
	}
	if (url.length == 0) {
		[self say:@"Give the peer's URL first."];
		return;
	}
	self.fetch.enabled = NO;
	[self.spinner startAnimation:nil];
	[self say:@"Asking the peer…"];
	__weak LSLPeers *weak = self;
	__weak NSMutableDictionary *weakPeer = peer;
	dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
		char *reply = lsl_fetch_peer_models((char *)url.UTF8String, (char *)key.UTF8String);
		NSString *json = reply != NULL ? str(reply) : @"{}";
		free(reply);
		main_async(^{
			[weak fetched:json forPeer:weakPeer];
		});
	});
}

- (void)fetched:(NSString *)json forPeer:(NSMutableDictionary *)peer {
	[self.spinner stopAnimation:nil];
	[self enable];
	if (peer == nil) {
		return; // removed meanwhile
	}
	NSDictionary *reply = [NSJSONSerialization JSONObjectWithData:[json dataUsingEncoding:NSUTF8StringEncoding] options:0 error:nil];
	NSString *error = [reply isKindOfClass:[NSDictionary class]] ? string(reply, @"error") : @"no reply";
	NSArray *ids = [reply isKindOfClass:[NSDictionary class]] ? reply[@"models"] : nil;
	if (error.length > 0 || ![ids isKindOfClass:[NSArray class]]) {
		[self say:error.length > 0 ? sentenceCase(error) : @"The peer's reply couldn't be read."];
		return;
	}
	NSMutableArray *models = peer[@"models"];
	NSMutableSet *listed = [NSMutableSet set];
	for (id i in ids) {
		if ([i isKindOfClass:[NSString class]]) {
			[listed addObject:i];
		}
	}
	// Models it no longer lists go, ticked or not (TODO item 88), but not
	// those added by hand, and nothing when it lists none: a peer answering
	// in the middle of a reload mustn't wipe the ticks. Cancel undoes it.
	NSMutableArray<NSString *> *removed = [NSMutableArray array];
	if (listed.count > 0) {
		NSIndexSet *gone = [models indexesOfObjectsPassingTest:^BOOL(NSDictionary *m, NSUInteger i, BOOL *stop) {
			return ![m[@"custom"] boolValue] && ![listed containsObject:m[@"id"]];
		}];
		for (NSDictionary *m in [models objectsAtIndexes:gone]) {
			[removed addObject:m[@"id"]];
		}
		[models removeObjectsAtIndexes:gone];
	}
	NSMutableSet *known = [NSMutableSet set];
	for (NSDictionary *m in models) {
		[known addObject:m[@"id"]];
	}
	NSUInteger added = 0;
	for (id i in ids) {
		if ([i isKindOfClass:[NSString class]] && ![known containsObject:i]) {
			[models addObject:[@{@"id" : i, @"on" : @NO, @"custom" : @NO} mutableCopy]];
			[known addObject:i];
			added++;
		}
	}
	sortModels(models);
	if (peer == self.selected) {
		[self applyFilter];
	}
	NSInteger skipped = [reply[@"skipped"] isKindOfClass:[NSNumber class]] ? [reply[@"skipped"] integerValue] : 0;
	NSString *message = listed.count == 0
		? @"It serves no models, so none were removed."
		: [NSString stringWithFormat:@"It serves %lu model%@; %lu new, unticked.", (unsigned long)listed.count, listed.count == 1 ? @"" : @"s",
		                             (unsigned long)added];
	if (removed.count > 0) {
		message = [message stringByAppendingFormat:@" Removed %lu it no longer serves: %@.", (unsigned long)removed.count, nameSome(removed)];
	}
	if (skipped > 0) {
		message = [message stringByAppendingFormat:@" %ld left out, with names llama-swap's config can't take "
		                                           @"(control characters, or too long).", (long)skipped];
	}
	[self say:message];
}

- (void)addPeer:(id)sender {
	[self.table.window makeFirstResponder:nil];
	[self.peers addObject:[@{
		@"name" : @"", @"url" : @"", @"key" : @"", @"models" : [NSMutableArray array],
		@"responseHeader" : string(self.timeoutDefaults, @"responseHeader"),
		@"connect" : string(self.timeoutDefaults, @"connect"),
		@"keepalive" : string(self.timeoutDefaults, @"keepalive"),
		@"disabled" : @NO,
	} mutableCopy]];
	NSInteger row = (NSInteger)self.peers.count - 1;
	[self.table reloadData];
	[self.table selectRowIndexes:[NSIndexSet indexSetWithIndex:(NSUInteger)row] byExtendingSelection:NO];
	editCell(self.table, [self.table columnWithIdentifier:@"name"], row);
}

- (void)removePeer:(id)sender {
	NSInteger row = self.table.selectedRow;
	if (row < 0) {
		return;
	}
	[self.table.window makeFirstResponder:nil];
	[self.peers removeObjectAtIndex:(NSUInteger)row];
	[self.table reloadData];
	[self showSelected];
}

// json is the peers, each with only its ticked models, those it lists and
// those added by hand apart, for the reply.
- (NSArray *)json {
	NSMutableArray *out = [NSMutableArray array];
	for (NSDictionary *p in self.peers) {
		NSMutableArray *models = [NSMutableArray array], *custom = [NSMutableArray array];
		for (NSDictionary *m in p[@"models"]) {
			if ([m[@"on"] boolValue]) {
				[[m[@"custom"] boolValue] ? custom : models addObject:m[@"id"]];
			}
		}
		[out addObject:@{
			@"name" : p[@"name"], @"url" : p[@"url"], @"keyVariable" : p[@"key"], @"models" : models, @"customModels" : custom,
			@"responseHeader" : p[@"responseHeader"], @"connect" : p[@"connect"], @"keepalive" : p[@"keepalive"],
			@"disabled" : [p[@"disabled"] boolValue] ? @YES : @NO,
		}];
	}
	return out;
}
@end

// peersTab lays out the Peers tab for p.
static NSView *peersTab(LSLPeers *p) {
	NSTableView *table = [[LSLTableView alloc] init];
	// Whether each peer is on: a checkbox without a heading, like the
	// models checklist's.
	NSTableColumn *peerOn = [[NSTableColumn alloc] initWithIdentifier:@"on"];
	peerOn.title = @"";
	peerOn.width = 22;
	NSTableColumn *name = [[NSTableColumn alloc] initWithIdentifier:@"name"];
	name.title = @"Name";
	name.width = 150;
	NSTableColumn *url = [[NSTableColumn alloc] initWithIdentifier:@"url"];
	url.title = @"URL";
	url.width = 348;
	[table addTableColumn:peerOn];
	[table addTableColumn:name];
	[table addTableColumn:url];
	table.dataSource = p;
	table.delegate = p;
	table.usesAlternatingRowBackgroundColors = YES;
	table.columnAutoresizingStyle = NSTableViewLastColumnOnlyAutoresizingStyle;
	p.table = table;
	NSScrollView *peerScroll = [[NSScrollView alloc] init];
	peerScroll.documentView = table;
	peerScroll.hasVerticalScroller = YES;
	peerScroll.borderType = NSBezelBorder;
	minWidth(peerScroll, 540);
	[peerScroll.heightAnchor constraintEqualToConstant:tableHeight].active = YES;
	NSButton *add = smallButton(NSImageNameAddTemplate, @"Add a peer", p, @selector(addPeer:));
	NSButton *remove = smallButton(NSImageNameRemoveTemplate, @"Remove the selected peer", p, @selector(removePeer:));

	p.key = [[NSPopUpButton alloc] init];
	p.key.target = p;
	p.key.action = @selector(keyChanged:);

	p.filter = [[NSSearchField alloc] init];
	p.filter.placeholderString = @"Filter";
	p.filter.sendsSearchStringImmediately = YES;
	p.filter.target = p;
	p.filter.action = @selector(filterChanged:);
	p.filter.delegate = p;
	[p.filter.widthAnchor constraintEqualToConstant:200].active = YES;
	p.fetch = [NSButton buttonWithTitle:@"Fetch Models" target:p action:@selector(fetch:)];
	p.spinner = [[NSProgressIndicator alloc] init];
	p.spinner.style = NSProgressIndicatorStyleSpinning;
	p.spinner.controlSize = NSControlSizeSmall;
	p.spinner.displayedWhenStopped = NO;
	// On its own line, the tab's width, up to two lines. Two lines of text
	// to start with, so the tab is sized for them; showSelected clears it.
	p.status = [NSTextField wrappingLabelWithString:@" \n "];
	p.status.font = [NSFont systemFontOfSize:NSFont.smallSystemFontSize];
	p.status.textColor = NSColor.secondaryLabelColor;
	// Wraps, and truncates only the second line: a truncating line break
	// mode would keep it to one.
	p.status.maximumNumberOfLines = 2;
	p.status.lineBreakMode = NSLineBreakByWordWrapping;
	p.status.cell.truncatesLastVisibleLine = YES;
	p.status.preferredMaxLayoutWidth = 540;

	NSTableView *list = [[LSLTableView alloc] init];
	NSTableColumn *on = [[NSTableColumn alloc] initWithIdentifier:@"on"];
	on.title = @"";
	on.width = 22;
	NSTableColumn *model = [[NSTableColumn alloc] initWithIdentifier:@"id"];
	model.title = @"Model";
	model.width = 430;
	// Right-aligned beside the ID: "custom" for a model added by hand.
	NSTableColumn *origin = [[NSTableColumn alloc] initWithIdentifier:@"origin"];
	origin.title = @"";
	origin.width = 60;
	origin.headerToolTip = customTip;
	// Only the ID's column takes up a change of width.
	on.resizingMask = NSTableColumnNoResizing;
	origin.resizingMask = NSTableColumnNoResizing;
	model.resizingMask = NSTableColumnAutoresizingMask;
	[list addTableColumn:on];
	[list addTableColumn:model];
	[list addTableColumn:origin];
	list.dataSource = p;
	list.delegate = p;
	list.usesAlternatingRowBackgroundColors = YES;
	list.columnAutoresizingStyle = NSTableViewUniformColumnAutoresizingStyle;
	p.list = list;
	NSScrollView *listScroll = [[NSScrollView alloc] init];
	listScroll.documentView = list;
	listScroll.hasVerticalScroller = YES;
	listScroll.borderType = NSBezelBorder;
	minWidth(listScroll, 540);
	[listScroll.heightAnchor constraintEqualToConstant:tableHeight].active = YES;

	NSButton *tick = [NSButton buttonWithTitle:@"Tick All Shown" target:p action:@selector(tickShown:)];
	NSButton *untick = [NSButton buttonWithTitle:@"Untick All Shown" target:p action:@selector(untickShown:)];
	p.count = label(@"");
	p.count.textColor = NSColor.secondaryLabelColor;
	p.addField = field(@"", @"A model it doesn't list", 260);
	p.addField.delegate = p;
	NSButton *addModel = [NSButton buttonWithTitle:@"Add" target:p action:@selector(addModel:)];

	// The timeouts, filled in with llama-swap's defaults for a new peer.
	NSTextField *(^seconds)(NSString *) = ^NSTextField *(NSString *tip) {
		NSTextField *f = field(@"", @"", 52);
		f.target = p;
		f.action = @selector(timeoutEdited:);
		f.cell.sendsActionOnEndEditing = YES;
		f.toolTip = tip;
		return f;
	};
	p.responseHeader = seconds(@"How long llama-swap waits for the peer to start answering: raise it for a slow machine, "
	                           @"or long prompts at a large context. llama-swap's default is 60. 0 means no limit.");
	p.connect = seconds(@"How long opening a connection to the peer may take. llama-swap's default is 30. 0 means no limit.");
	p.keepalive = seconds(@"The connection's TCP keep-alive. llama-swap's default is 30. 0 means no limit.");
	NSTextField *noLimit = label(@"0 means no limit");
	noLimit.font = [NSFont systemFontOfSize:NSFont.smallSystemFontSize];
	noLimit.textColor = NSColor.secondaryLabelColor;

	NSTextField *s1 = label(@"s"), *s2 = label(@"s"), *s3 = label(@"s");
	NSStackView *timeouts = row(@[ label(@"Wait for a reply:"), p.responseHeader, s1, label(@"Connect:"), p.connect, s2,
	                              label(@"Keep-alive:"), p.keepalive, s3, noLimit ]);
	for (NSTextField *unit in @[ s1, s2, s3 ]) {
		[timeouts setCustomSpacing:16 afterView:unit];
	}

	// The longer of its two texts, for sizing the tab; setManaged sets the
	// real one.
	p.managedHint = hint(@"The app writes these to llama-swap's peers, in its managed config folder. Keep each peer in one place: "
	                     @"a peer also in your own config stops llama-swap from loading.");
	p.detail = @[ remove, p.key, p.responseHeader, p.connect, p.keepalive, p.filter, p.fetch, list, tick, untick, p.addField, addModel ];
	p.all = @[ table, add ];

	// The warning stays on screen (item 46); what the menu offers is
	// explained in its tooltip, as the dialog's explanations are (item 48).
	// Both on the row could be wider than the tab, with a long item such as
	// "NAME (not a secret variable)" widening the menu, and AppKit then cut
	// off either one. Now the menu gives way, shortening its title with "…".
	NSTextField *keyHint = label(@"sent to this peer with every request");
	keyHint.font = [NSFont systemFontOfSize:NSFont.smallSystemFontSize];
	keyHint.textColor = NSColor.secondaryLabelColor;
	[p.key setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
	NSTextField *keyLabel = label(@"Key:");
	explain(@"One of the secret variables on the Secrets tab, or None. llama-swap sends it to this peer with every "
	        @"request, as Authorization: Bearer and x-api-key.",
	        @[ keyLabel, p.key ]);
	NSTextField *title = label(@"Peers");
	title.font = [NSFont boldSystemFontOfSize:NSFont.systemFontSize];
	explain(@"Other llama-swaps, or servers with the same API, whose models llama-swap offers as name/model.", @[ title, peerScroll ]);
	NSStackView *peerButtons = row(@[ add, remove ]);
	NSStackView *v = column(@[
		title,
		peerScroll,
		peerButtons,
		row(@[ keyLabel, p.key, keyHint ]),
		timeouts,
		row(@[ label(@"Models:"), p.filter, p.fetch, p.spinner ]),
		p.status,
		listScroll,
		row(@[ tick, untick, p.count ]),
		row(@[ p.addField, addModel ]),
		p.managedHint,
	]);
	[v setCustomSpacing:12 afterView:peerButtons];
	[v setCustomSpacing:12 afterView:timeouts];
	stretched(v, @[ peerScroll, listScroll ]);
	return v;
}

char *lsl_preferences(const char *json, int *result) {
	NSData *data = [str(json) dataUsingEncoding:NSUTF8StringEncoding];
	NSDictionary *in = [NSJSONSerialization JSONObjectWithData:data options:0 error:nil];
	if (![in isKindOfClass:[NSDictionary class]]) {
		in = @{};
	}
	__block char *out = NULL;
	__block int res = 0;
	on_main(^{
		ensure_edit_menu();
		LSLPrefsController *c = [[LSLPrefsController alloc] init];

		// General.
		c.binary = field(string(in, @"binary"), string(in, @"foundBinary"), 340);
		c.config = field(string(in, @"config"), @"", 340);
		NSButton *chooseBinary = [NSButton buttonWithTitle:@"Choose…" target:c action:@selector(chooseBinary:)];
		NSButton *chooseConfig = [NSButton buttonWithTitle:@"Choose…" target:c action:@selector(chooseConfig:)];
		c.listenHost = field(string(in, @"listenHost"), @"127.0.0.1", 180);
		c.listenPort = field(string(in, @"listenPort"), [in[@"https"] boolValue] ? @"8443" : @"8080", 64);
		c.listenHost.delegate = c;
		c.listenPort.delegate = c;
		NSTextField *listenLabel = label(@"Listen on:"), *portLabel = label(@"Port:");
		explain(@"The address llama-swap listens on: 127.0.0.1 for this Mac only, 0.0.0.0 for every network it's on, "
		        @"or one of this Mac's addresses.",
		        @[ listenLabel, c.listenHost ]);
		explain(@"llama-swap's port. Empty, it's 8080, or 8443 with HTTPS (the Security tab); ticking HTTPS switches "
		        @"one to the other, and leaves any other port alone.",
		        @[ portLabel, c.listenPort ]);
		c.env = [[LSLSecretTable alloc] initWithRows:in[@"env"]];
		c.env.plain = YES;
		c.env.placeholder = @"NAME";
		// As wide as the tab, like the Secrets tab's tables (filling its
		// grid row, below).
		NSView *envTable = secretTable(c.env, @"Variable", @"Value", 540);
		c.dirMode = [[NSPopUpButton alloc] init];
		NSArray *dirModes = @[ @[ @"off", @"None" ], @[ @"own", @"Your own folder" ], @[ @"managed", @"Managed by the app" ] ];
		for (NSArray *m in dirModes) {
			[c.dirMode addItemWithTitle:m[1]];
			c.dirMode.lastItem.representedObject = m[0];
		}
		NSInteger dirMode = [c.dirMode indexOfItemWithRepresentedObject:string(in, @"configDirMode")];
		[c.dirMode selectItemAtIndex:dirMode >= 0 ? dirMode : 0];
		c.dirMode.target = c;
		c.dirMode.action = @selector(dirModeChanged:);
		c.configDir = field(@"", @"", 340);
		c.ownDir = string(in, @"configDir");
		c.managedDir = string(in, @"managedConfigDir");
		c.chooseDir = [NSButton buttonWithTitle:@"Choose…" target:c action:@selector(chooseConfigDir:)];
		c.showDir = [NSButton buttonWithTitle:@"Show in Finder" target:c action:@selector(showConfigDir:)];
		NSButton *watch = checkbox(@"Reload the config when it changes", in[@"watchConfig"]);
		NSTextField *seconds = field(string(in, @"healthCheckSeconds"), @"60", 60);
		NSButton *skip = checkbox(@"Skip a check when llama-swap has been busy since the last one", in[@"healthCheckSkipWhenActive"]);
		NSButton *autoStart = checkbox(@"Start llama-swap when the app opens", in[@"autoStart"]);
		NSButton *unloadFaulted = checkbox(@"Unload a model as soon as its GPU backend fails, instead of asking", in[@"unloadOnGpuFault"]);
		NSButton *markUpdated = checkbox(@"Mark models whose server program was updated since they loaded", in[@"markUpdatedModels"]);
		NSView *empty = NSGridCell.emptyContentView;
		NSTextField *binaryLabel = label(@"llama-swap binary:");
		explain(@"Leave empty to look in the usual install locations.", @[ binaryLabel, c.binary ]);
		NSTextField *dirLabel = label(@"Config folder:");
		explain(@"llama-swap also reads the folder's .yaml files. Managed by the app is a folder the app keeps "
		        @"for the settings it writes for llama-swap, such as Require these keys (API Keys tab).",
		        @[ dirLabel, c.dirMode ]);
		// A title above it, like the lists on the other tabs.
		NSTextField *envTitle = label(@"Environment");
		envTitle.font = [NSFont boldSystemFontOfSize:NSFont.systemFontSize];
		explain(@"Variables for llama-swap and the commands its config runs. Values are used exactly as typed, "
		        @"quotes included: for a path with spaces, quote it where llama-swap's config uses it.",
		        @[ envTitle, envTable ]);
		// The paths and the address in a grid at its own width, its labels
		// lined up on the right as on the Logs tab; the rest in a column
		// below, from the same left edge, Environment as wide as the tab
		// (General fills it) like the lists on the other tabs.
		NSGridView *paths = grid(@[
			@[ binaryLabel, row(@[ c.binary, chooseBinary ]) ],
			@[ label(@"Config file:"), row(@[ c.config, chooseConfig ]) ],
			// Show in Finder beside the menu, so the folder's row is no wider
			// than the binary's and config's.
			@[ dirLabel, row(@[ c.dirMode, c.showDir ]) ],
			@[ empty, row(@[ c.configDir, c.chooseDir ]) ],
			@[ empty, watch ],
			@[ listenLabel, row(@[ c.listenHost, portLabel, c.listenPort ]) ],
			@[ empty, hint(@"Use 0.0.0.0 for other machines to reach llama-swap. They can then use all of it, "
			                @"including unloading models and reading logs, unless its config sets API keys (API Keys tab).") ],
		]);
		hugLabels(paths);
		NSStackView *healthRow = row(@[ label(@"Health check every:"), seconds, label(@"seconds") ]);
		NSMutableArray *generalViews = [@[ paths, envTitle, envTable, healthRow, skip, unloadFaulted, markUpdated, autoStart ] mutableCopy];
		// args has no field any more (TODO item 34), but it still changes
		// what llama-swap runs, so it's shown when there are any.
		NSString *extra = [[string(in, @"args") componentsSeparatedByCharactersInSet:NSCharacterSet.newlineCharacterSet]
			componentsJoinedByString:@" "];
		extra = [extra stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceCharacterSet];
		if (extra.length > 0) {
			NSTextField *args = label(extra);
			args.textColor = NSColor.secondaryLabelColor;
			args.lineBreakMode = NSLineBreakByTruncatingMiddle;
			NSString *why = @"From prefs.json, for llama-swap flags newer than the app; change them there.";
			args.toolTip = [NSString stringWithFormat:@"%@\n\n%@", extra, why]; // the whole of them, when cut short
			[args.widthAnchor constraintLessThanOrEqualToConstant:420].active = YES;
			NSTextField *argsLabel = label(@"Extra arguments:");
			argsLabel.toolTip = why;
			[generalViews addObject:row(@[ argsLabel, args ])];
		}
		NSStackView *general = column(generalViews);
		[general setCustomSpacing:16 afterView:paths];
		[general setCustomSpacing:16 afterView:envTable];
		stretched(general, @[ envTable ]);

		// Logs.
		c.launcherLog = field(string(in, @"launcherLog"), string(in, @"defaultLauncherLog"), 340);
		c.ownLog = field(string(in, @"llamaSwapLogFile"), string(in, @"defaultLlamaSwapLog"), 340);
		NSButton *chooseLauncherLog = [NSButton buttonWithTitle:@"Choose…" target:c action:@selector(chooseLauncherLog:)];
		c.chooseOwnLog = [NSButton buttonWithTitle:@"Choose…" target:c action:@selector(chooseOwnLog:)];
		c.logMode = [[NSPopUpButton alloc] init];
		NSArray *modes = @[ @[ @"launcher", @"In the launcher log" ], @[ @"file", @"In its own file" ], @[ @"off", @"Not saved" ] ];
		for (NSArray *m in modes) {
			[c.logMode addItemWithTitle:m[1]];
			c.logMode.lastItem.representedObject = m[0];
		}
		NSInteger mode = [c.logMode indexOfItemWithRepresentedObject:string(in, @"llamaSwapLog")];
		[c.logMode selectItemAtIndex:mode >= 0 ? mode : 0];
		c.logMode.target = c;
		c.logMode.action = @selector(logModeChanged:);
		[c logModeChanged:nil];
		NSTextField *launcherLabel = label(@"Launcher log:");
		NSTextField *outputLabel = label(@"llama-swap's output:");
		NSTextField *ownLabel = label(@"llama-swap log:");
		NSString *rotation = @" Each log is rotated at 10 MB, keeping 5 old files. A log in Desktop, Documents, Downloads, "
		                     @"iCloud Drive or on an external disk makes macOS ask the app for access, once.";
		explain([@"The app's own notes and crash reports, and llama-swap's output when it goes here." stringByAppendingString:rotation],
		        @[ launcherLabel, c.launcherLog ]);
		explain(@"In the launcher log: with the app's own notes, each line as llama-swap writes it.\n"
		        @"In its own file: exactly as llama-swap writes it, nothing added, for a log collector to read, say.\n"
		        @"Not saved: the app still keeps its last lines in memory, for alerts and llsl.",
		        @[ outputLabel, c.logMode ]);
		explain([@"llama-swap's output, exactly as it writes it." stringByAppendingString:rotation], @[ ownLabel, c.ownLog ]);
		NSGridView *logs = grid(@[
			@[ launcherLabel, row(@[ c.launcherLog, chooseLauncherLog ]) ],
			@[ outputLabel, c.logMode ],
			@[ ownLabel, row(@[ c.ownLog, c.chooseOwnLog ]) ],
		]);

		// Tweaks: settings that fit no other tab. How long a secret copied
		// on the API Keys and Secrets tabs stays on the clipboard: fixed choices, or never.
		NSPopUpButton *clearAfter = [[NSPopUpButton alloc] init];
		for (NSArray *choice in @[ @[ @10, @"10 seconds" ], @[ @30, @"30 seconds" ], @[ @60, @"60 seconds" ],
		                           @[ @90, @"90 seconds" ], @[ @120, @"2 minutes" ], @[ @300, @"5 minutes" ],
		                           @[ @0, @"Never" ] ]) {
			[clearAfter addItemWithTitle:choice[1]];
			clearAfter.lastItem.tag = [choice[0] integerValue];
		}
		id given = in[@"clipboardSeconds"];
		if (![given isKindOfClass:[NSNumber class]] || ![clearAfter selectItemWithTag:[given integerValue]]) {
			[clearAfter selectItemWithTag:90];
		}
		NSTextField *clearLabel = label(@"Clear a copied secret after:");
		explain(@"Copy, on the API Keys and Secrets tabs, puts a key or a secret variable on the clipboard for this Mac only, marked so that "
		        @"clipboard managers don't record it. After this long the app clears it, unless something else has been "
		        @"copied since. Quitting the app clears it too. With Never, it stays until something else is copied.",
		        @[ clearLabel, clearAfter ]);
		NSButton *keepPaused = checkbox(@"Keep inference paused when llama-swap restarts", in[@"keepPausedOnRestart"]);
		explain(@"After Pause All, the app pauses llama-swap again whenever it starts it (Restart, a restart from Settings, "
		        @"after a crash), until Resume All. Unticked, a restart resumes, even when llama-swap (from v285) keeps a "
		        @"pause in its store. Quitting the app forgets the pause, unless the box below is ticked.",
		        @[ keepPaused ]);
		// The second needs the first: an app restart restarts llama-swap.
		NSButton *keepPausedApp = checkbox(@"Keep inference paused when Llama Swap Launcher restarts", in[@"keepPausedOnAppRestart"]);
		explain(@"With the box above, a pause also outlasts quitting and reopening the app: an upgrade, a restart of the Mac "
		        @"with Launch at Login. When it opens, the app pauses llama-swap again as it starts it, until Resume All. "
		        @"Unticked, the app starts with inference running.",
		        @[ keepPausedApp ]);
		c.keepPaused = keepPaused;
		c.keepPausedApp = keepPausedApp;
		keepPaused.target = c;
		keepPaused.action = @selector(keepPausedChanged:);
		[c keepPausedChanged:nil];
		NSView *keepPausedAppRow = underTitle(keepPausedApp, keepPaused);
		// Native notifications (TODO item 60), first: the setting most will
		// look for. Its hint is a warning that changes with macOS's setting.
		c.notifications = checkbox(@"Native notifications", in[@"notifications"]);
		explain(@"Problems that need you are posted as macOS notifications, in place of the alerts for them. "
		        @"Time-sensitive: llama-swap stopping with a problem or not responding, and a model's GPU backend failing "
		        @"(with an Unload button). Ordinary: llama-swap restarting after a crash, a faulted model unloaded "
		        @"automatically, and llama-swap refusing the app. A Focus lets the time-sensitive ones through if it "
		        @"allows the app; to keep them on screen until dismissed, choose Persistent in System Settings → "
		        @"Notifications. Unticked, the alerts come back.",
		        @[ c.notifications ]);
		NSString *appName = [NSBundle.mainBundle objectForInfoDictionaryKey:@"CFBundleDisplayName"] ?: @"Llama Swap Launcher";
		c.notificationsHint = hint([NSString stringWithFormat:@"macOS isn't showing the app's notifications, so problems show as "
		                                                      @"alerts. To use them, allow them in System Settings → "
		                                                      @"Notifications → %@.", appName]);
		c.notificationsBlocked = [in[@"notificationsBlocked"] boolValue];
		c.notifications.target = c;
		c.notifications.action = @selector(notificationsChanged:);
		[c notificationsChanged:nil];
		// The box and its hint together, so a hidden hint leaves no gap.
		NSStackView *notificationsGroup = column(@[ c.notifications, c.notificationsHint ]);
		notificationsGroup.spacing = 4;
		// The daily update check (TODO item 64), off by default.
		NSButton *checkUpdates = checkbox(@"Check for updates daily", in[@"checkForUpdates"]);
		explain(@"Once a day, the app asks GitHub whether a newer release of Llama Swap Launcher is out, and if one is, "
		        @"says so in the menu and with a notification, linking to its release page. It never downloads or "
		        @"installs anything. A check is one request to GitHub's API, naming the app and its version, from your "
		        @"Mac's address. Check for Updates… in the menu checks at once, ticked or not.",
		        @[ checkUpdates ]);
		// Restart on update (TODO item 65): only where Homebrew manages the
		// app, which a link beside it explains elsewhere; and under it, the
		// notification after one.
		c.homebrewManaged = [in[@"homebrewManaged"] boolValue];
		c.homebrewHelp = string(in, @"homebrewHelp");
		c.restartOnUpdate = checkbox(@"Restart on update", in[@"restartOnUpdate"]);
		explain(@"When Homebrew installs a newer version over the running app (brew upgrade), the app restarts into it "
		        @"once llama-swap has no requests in flight, keeping a pause. Only for a copy Homebrew manages: the Finder "
		        @"won't replace a running app. Unticked, this version keeps running until you quit it; the menu offers "
		        @"Restart into Version x.y.z.",
		        @[ c.restartOnUpdate ]);
		c.restartOnUpdate.target = c;
		c.restartOnUpdate.action = @selector(restartChanged:);
		NSButton *homebrewLink = [NSButton buttonWithTitle:@"" target:c action:@selector(openHomebrewHelp:)];
		homebrewLink.bordered = NO;
		homebrewLink.attributedTitle = [[NSAttributedString alloc] initWithString:@"Requires a Homebrew install" attributes:@{
			NSForegroundColorAttributeName : NSColor.linkColor,
			NSUnderlineStyleAttributeName : @(NSUnderlineStyleSingle),
			NSFontAttributeName : [NSFont systemFontOfSize:NSFont.smallSystemFontSize],
		}];
		homebrewLink.toolTip = c.homebrewHelp;
		homebrewLink.hidden = c.homebrewManaged; // shown only where it's needed
		NSStackView *restartRow = row(@[ c.restartOnUpdate, homebrewLink ]);
		c.notifyOnRestart = checkbox(@"Notify after an update restart", in[@"notifyOnUpdateRestart"]);
		explain(@"After the app has restarted into a new version, post a notification saying so. Needs Native "
		        @"notifications and Restart on update.",
		        @[ c.notifyOnRestart ]);
		NSView *notifyRow = underTitle(c.notifyOnRestart, c.restartOnUpdate);
		[c restartChanged:nil];
		// The GPU's memory limit (TODO item 51), last: the one setting here
		// that reaches beyond the app. The line under it says what's in
		// effect (from Go); the warning follows the field.
		c.wiredUsable = [in[@"wiredUsable"] boolValue];
		c.wiredTotal = [in[@"wiredTotalGB"] integerValue];
		c.wiredSuggested = [in[@"wiredSuggestedGB"] integerValue];
		c.wiredMin = [in[@"wiredMinGB"] integerValue];
		c.wiredMax = [in[@"wiredMaxGB"] integerValue];
		c.wiredBox = checkbox(@"Raise the GPU's memory limit", in[@"wiredLimit"]);
		explain(@"Lets the GPU use more of the Mac's memory than macOS's default allows, so bigger models fit. The app's "
		        @"helper, which you allow once in System Settings → General → Login Items & Extensions, sets "
		        @"iogpu.wired_limit_mb as root, and again at every startup. Each change asks for Touch ID, an Apple Watch "
		        @"or your password. Unticking returns the GPU to macOS's default at once, and removes the helper.",
		        @[ c.wiredBox ]);
		c.wiredBox.target = c;
		c.wiredBox.action = @selector(wiredChanged:);
		c.wiredField = field(string(in, @"wiredLimitGB"), [NSString stringWithFormat:@"%ld", (long)c.wiredSuggested], 52);
		c.wiredField.delegate = c;
		NSTextField *wiredLabel = label(@"Up to:");
		NSTextField *wiredOf = label([NSString stringWithFormat:@"GB of %ld GB", (long)c.wiredTotal]);
		explain([NSString stringWithFormat:@"In whole GB. The suggestion, %ld GB, leaves macOS %ld GB; macOS always keeps "
		                                   @"at least %ld. More for the GPU leaves less for apps and macOS itself, which "
		                                   @"can make the Mac swap or stall while a big model is loaded.",
		                                   (long)c.wiredSuggested, (long)(c.wiredTotal - c.wiredSuggested), (long)(c.wiredTotal - c.wiredMax)],
		        @[ wiredLabel, c.wiredField, wiredOf ]);
		NSTextField *wiredState = hint(string(in, @"wiredState"));
		// The longer of its texts, for sizing the tab; wiredChanged sets the
		// real one, or hides it.
		c.wiredWarning = hint([NSString stringWithFormat:@"That leaves macOS %ld GB, less than the %ld GB suggested for a %ld GB Mac: "
		                                                 @"with a big model loaded, the Mac may swap or stall.",
		                                                 (long)(c.wiredTotal - c.wiredMax), (long)(c.wiredTotal - c.wiredSuggested), (long)c.wiredTotal]);
		NSStackView *wiredDetail = column(@[ row(@[ wiredLabel, c.wiredField, wiredOf ]), wiredState, c.wiredWarning ]);
		wiredDetail.spacing = 4;
		NSView *wiredRow = underTitle(wiredDetail, c.wiredBox);
		[c wiredChanged:nil];

		NSStackView *tweaks = column(@[ notificationsGroup, checkUpdates, restartRow, notifyRow, grid(@[ @[ clearLabel, clearAfter ] ]),
		                                keepPaused, keepPausedAppRow, c.wiredBox, wiredRow ]);
		[tweaks setCustomSpacing:16 afterView:notificationsGroup];
		[tweaks setCustomSpacing:16 afterView:checkUpdates];
		[tweaks setCustomSpacing:16 afterView:notifyRow];
		[tweaks setCustomSpacing:16 afterView:keepPausedAppRow];
		[tweaks setCustomSpacing:4 afterView:c.wiredBox];

		// API Keys: the keys, each with what it may use (TODO item 96); then
		// Secrets: the secret environment variables.
		c.keys = [[LSLSecretTable alloc] initWithRows:in[@"apiKeys"]];
		c.keys.prefix = string(in, @"keyPrefix");
		c.keys.capitals = YES;
		c.keys.generates = YES;
		c.keys.placeholder = @"NAME";
		c.keys.hasAccess = YES;
		id version = in[@"llamaSwapVersion"];
		c.llamaSwapVersion = [version isKindOfClass:[NSNumber class]] ? [version integerValue] : 0;
		__weak LSLPrefsController *weak = c;
		c.keys.namesChanged = ^{
			[weak refreshAppKey];
			[weak keysChanged:nil]; // the app's key may be another row now
		};
		c.keys.accessText = ^NSString *(NSDictionary *row) {
			return [weak accessTextFor:row];
		};
		c.keys.selectionChanged = ^{
			[weak showAccess];
		};
		c.vars = [[LSLSecretTable alloc] initWithRows:in[@"secretEnv"]];
		c.vars.placeholder = @"HF_TOKEN";
		c.vars.namesChanged = ^{
			[weak.peers refreshKeys]; // a peer's key is one of these
		};
		// The choice as it stands, saved or not, as the values are.
		__weak NSPopUpButton *weakClear = clearAfter;
		c.keys.clearAfter = c.vars.clearAfter = c.clearAfter = ^NSTimeInterval {
			return weakClear ? (NSTimeInterval)weakClear.selectedTag : 90;
		};
		c.appKey = [[NSPopUpButton alloc] init];
		c.appKey.target = c;
		c.appKey.action = @selector(keysChanged:);
		// A menu is as wide as its longest item, and a long key name made
		// the whole dialog wider: it gives way instead, as the Peers tab's
		// Key menu does, shortening its title with "…".
		[c.appKey setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
		[c refreshAppKey];
		NSInteger chosen = [c.appKey indexOfItemWithRepresentedObject:string(in, @"appApiKey")];
		if (chosen >= 0) {
			[c.appKey selectItemAtIndex:chosen];
		}
		c.keysExample = [NSString stringWithFormat:@"apiKeys: [\"${env.%@NAME}\", …]", c.keys.prefix];
		c.manageKeys = checkbox(@"Require these keys in llama-swap", in[@"manageApiKeys"]);
		c.manageKeys.target = c;
		c.manageKeys.action = @selector(keysChanged:);
		// The longer of its two texts, for sizing the tab; dirModeChanged
		// sets the real one.
		c.manageKeysHint = hint([NSString stringWithFormat:@"Needs Config folder: Managed by the app, on the General tab. "
		                                                   @"Until then, list them in llama-swap's config yourself:\n%@", c.keysExample]);
		NSTextField *keysTitle = label(@"API keys");
		keysTitle.font = [NSFont boldSystemFontOfSize:NSFont.systemFontSize];
		NSTextField *varsTitle = label(@"Secret environment variables");
		varsTitle.font = keysTitle.font;
		NSView *keysTable = secretTable(c.keys, @"Variable", @"Key", 540);
		NSView *varsTable = secretTable(c.vars, @"Variable", @"Value", 540);
		// On the whole box, column headers and buttons included.
		explain(@"Kept in your login keychain. From llama-swap v282, the app gives it only their hashes, "
		        @"except its own key, which it sends on its own requests.",
		        @[ keysTitle, keysTable ]);
		explain(@"Like Environment on the General tab, for values to keep out of files, such as HF_TOKEN. "
		        @"Kept in your login keychain.",
		        @[ varsTitle, varsTable ]);
		NSTextField *appKeyLabel = label(@"The app uses:");
		explain(@"Any of the keys works; the app sends this one on its own requests.", @[ appKeyLabel, c.appKey ]);
		NSStackView *appKeyRow = row(@[ appKeyLabel, c.appKey ]);

		// What the selected key may use: everything, or only what's ticked,
		// as llama-swap's grants (root; operator, inference, upstream and
		// model patterns).
		c.accessTitle = label(@"What a key may use");
		c.accessTitle.font = keysTitle.font;
		// Radio buttons with one action and one superview act as a group.
		c.accessAll = [NSButton radioButtonWithTitle:@"Everything" target:c action:@selector(accessChanged:)];
		c.accessSome = [NSButton radioButtonWithTitle:@"Only what's ticked:" target:c action:@selector(accessChanged:)];
		c.accessOperator = [NSButton checkboxWithTitle:@"The web UI, its logs, and unloading and pausing models"
		                                        target:c
		                                        action:@selector(accessChanged:)];
		c.accessInference = [NSButton checkboxWithTitle:@"Models, through the API (/v1/…)" target:c action:@selector(accessChanged:)];
		c.accessUpstream = [NSButton checkboxWithTitle:@"Model servers directly (/upstream/…)" target:c action:@selector(accessChanged:)];
		NSTextView *models;
		NSScrollView *modelsArea = area(@"", c, &models);
		c.accessModels = models;
		c.accessModelsLabel = label(@"Models:");
		explain(@"llama-swap's root grant: everything, as every key had before. The app's own key always has it.", @[ c.accessAll ]);
		explain(@"The operator grant: signing in to llama-swap's web UI, its activity and logs, and unloading and pausing "
		        @"models (/ui, /api, /logs, /metrics, /running). The Playground also needs Models.",
		        @[ c.accessOperator ]);
		explain(@"The inference grant: llama-swap's API, such as /v1/chat/completions and /v1/models, for the models below.",
		        @[ c.accessInference ]);
		explain(@"The upstream grant: each model's own server, through /upstream/<model>/ (and /comfyui, /audiocpp), "
		        @"for the models below.",
		        @[ c.accessUpstream ]);
		explain(@"One pattern per line: * matches within one part of a model's name, ** across parts, so ** is every model. "
		        @"A peer's models are peer/model.",
		        @[ c.accessModelsLabel, modelsArea ]);
		NSStackView *modelsRow = row(@[ c.accessModelsLabel, modelsArea ]);
		modelsRow.alignment = NSLayoutAttributeTop;
		NSView *ticked = underTitle(column(@[ c.accessOperator, c.accessInference, c.accessUpstream, modelsRow ]), c.accessSome);
		c.accessHint = hint(@"");
		NSStackView *keysView = column(@[
			keysTitle,
			keysTable,
			c.manageKeys,
			c.manageKeysHint,
			appKeyRow,
			c.accessTitle,
			c.accessAll,
			c.accessSome,
			ticked,
			c.accessHint,
		]);
		[keysView setCustomSpacing:20 afterView:appKeyRow];
		stretched(keysView, @[ keysTable ]);
		NSStackView *secrets = column(@[ varsTitle, varsTable ]);
		stretched(secrets, @[ varsTable ]);

		// Security: which web pages may use llama-swap.
		NSTextField *webTitle = label(@"Web pages");
		webTitle.font = [NSFont boldSystemFontOfSize:NSFont.systemFontSize];
		c.corsRestrict = checkbox(@"Only let these web pages use llama-swap", in[@"corsRestrict"]);
		c.corsRestrict.target = c;
		c.corsRestrict.action = @selector(corsChanged:);
		NSTextView *origins;
		NSScrollView *originsArea = area(string(in, @"corsOrigins"), c, &origins);
		c.corsOrigins = origins;
		c.corsCredentials = checkbox(@"Let them send cookies and Authorization headers", in[@"corsAllowCredentials"]);
		c.corsPrivate = checkbox(@"Let them reach llama-swap on this network from a public site (Private Network Access)",
		                         in[@"corsAllowPrivateNetwork"]);
		c.corsMaxAge = field(string(in, @"corsMaxAge"), @"", 80);
		// The longer of its two texts, for sizing the tab; corsChanged sets
		// the real one.
		c.corsHint = hint(@"The app writes these to llama-swap's security.cors, in its managed config folder. Pages listed in your own "
		                  @"config count too; a switch or cache time set differently there stops llama-swap from loading.");
		NSTextField *pagesWarning = hint(@"By default llama-swap lets any web page use it, including pages open in your browser now. "
		                                 @"This limits it to the pages you list. A page can still send a simple request, such as an "
		                                 @"unload, without reading the reply; API keys stop that (API Keys tab).");
		explain(@"One per line, as the browser shows it, such as http://localhost:3000: no path, no trailing slash.",
		        @[ originsArea, c.corsOrigins ]);
		NSStackView *cacheRow = row(@[ label(@"Browsers may cache a check for:"), c.corsMaxAge, label(@"seconds") ]);

		// HTTPS, with the user's own certificate and key (TODO item 35).
		NSTextField *httpsTitle = label(@"HTTPS");
		httpsTitle.font = [NSFont boldSystemFontOfSize:NSFont.systemFontSize];
		c.httpsBox = checkbox(@"Serve llama-swap over HTTPS", in[@"https"]);
		c.httpsBox.target = c;
		c.httpsBox.action = @selector(httpsToggled:);
		// Whose certificate (TODO item 95; beta, the maintainer: it rests on
		// mechanics that are new).
		c.httpsSource = [[NSPopUpButton alloc] init];
		[c.httpsSource addItemWithTitle:@"Your own certificate"];
		c.httpsSource.lastItem.tag = 0;
		[c.httpsSource addItemWithTitle:@"Made by the app (beta)"];
		c.httpsSource.lastItem.tag = 1;
		[c.httpsSource selectItemWithTag:[in[@"httpsMadeByApp"] boolValue] ? 1 : 0];
		c.httpsSource.target = c;
		c.httpsSource.action = @selector(httpsSourceChanged:);
		explain(@"Your own certificate: files from an authority, for this Mac's name on your network. Made by the app (beta): "
		        @"one for this Mac's local names (localhost and its name.local), from a local authority of the app's whose key "
		        @"stays in this Mac's Secure Enclave, renewed about every two months, with a restart of llama-swap while "
		        @"nothing is loaded.",
		        @[ c.httpsSource ]);
		c.httpsExport = [NSButton buttonWithTitle:@"Export Authority Certificate…" target:c action:@selector(exportAuthority:)];
		c.httpsTrust = [NSButton buttonWithTitle:@"Stop Trusting on This Mac…" target:c action:@selector(trustAuthority:)];
		explain(@"Saves the app's local authority's certificate, for other Macs, iPhones and browsers to trust, so they accept "
		        @"llama-swap's certificate. It's public: it holds no key. llsl ca prints it too.",
		        @[ c.httpsExport ]);
		explain(@"Adds the authority to your login keychain, trusted for websites, so browsers on this Mac accept llama-swap's "
		        @"certificate. macOS asks for your password. Its own limits keep it to this Mac's local names.",
		        @[ c.httpsTrust ]);
		c.httpsAuthorityRow = row(@[ c.httpsExport, c.httpsTrust ]);
		c.httpsCert = field(string(in, @"httpsCertificate"), @"", 340);
		c.httpsKey = field(string(in, @"httpsKey"), @"", 340);
		c.httpsLink = field(string(in, @"httpsLinkHost"), @"", 340);
		for (NSTextField *f in @[ c.httpsCert, c.httpsKey, c.httpsLink ]) {
			f.delegate = c;
		}
		c.httpsChooseCert = [NSButton buttonWithTitle:@"Choose…" target:c action:@selector(chooseCertificate:)];
		c.httpsChooseKey = [NSButton buttonWithTitle:@"Choose…" target:c action:@selector(chooseKey:)];
		NSTextField *certLabel = label(@"Certificate:"), *keyLabel = label(@"Private key:"), *linkLabel = label(@"Address for links:");
		explain(@"llama-swap serves HTTPS on its port, instead of HTTP, with your certificate and key. Browsers, scripts and "
		        @"other llama-swaps that list it as a peer then need https://. Only while llama-swap listens beyond this Mac "
		        @"(the General tab): a certificate can't name 127.0.0.1.",
		        @[ c.httpsBox ]);
		explain(@"A PEM file, best the bundle: your certificate followed by its authority's intermediates. llama-swap reads it "
		        @"when it starts, so a renewed certificate needs llama-swap restarted.",
		        @[ certLabel, c.httpsCert ]);
		explain(@"The certificate's private key, a PEM file, unencrypted, that only you can read (chmod 600).", @[ keyLabel, c.httpsKey ]);
		explain(@"The name in links to llama-swap, such as Open llama-swap UI's, which the certificate must cover. Empty, the app "
		        @"uses this Mac's own name, or a name from the certificate.",
		        @[ linkLabel, c.httpsLink ]);
		NSGridView *httpsFiles = grid(@[
			@[ certLabel, row(@[ c.httpsCert, c.httpsChooseCert ]) ],
			@[ keyLabel, row(@[ c.httpsKey, c.httpsChooseKey ]) ],
			@[ linkLabel, c.httpsLink ],
		]);
		hugLabels(httpsFiles);
		// The longest it's likely to be, for sizing the tab; httpsChanged sets
		// the real one.
		c.httpsStatus = hint(@"localhost, a-long-mac-name.local, 127.0.0.1, ::1, until 17 September 2027, renewed 30 days before.\n"
		                     @"This Mac doesn't trust its authority yet, so its browsers warn: Trust on This Mac.\n"
		                     @"Open llama-swap UI: https://a-long-mac-name.local:8443/ui");
		c.httpsStatus.preferredMaxLayoutWidth = 540;

		NSStackView *security = column(@[
			webTitle,
			pagesWarning,
			c.corsRestrict,
			originsArea,
			c.corsCredentials,
			c.corsPrivate,
			cacheRow,
			c.corsHint,
			httpsTitle,
			row(@[ c.httpsBox, c.httpsSource ]),
			httpsFiles,
			c.httpsStatus,
			c.httpsAuthorityRow,
		]);
		[security setCustomSpacing:12 afterView:pagesWarning];
		[security setCustomSpacing:12 afterView:originsArea];
		[security setCustomSpacing:12 afterView:cacheRow];
		[security setCustomSpacing:20 afterView:c.corsHint];
		stretched(security, @[ originsArea ]);

		// Sign-In: how long browsers stay signed in to llama-swap's web UI,
		// and whether a sign-in outlasts its restarts (ui.session, v285;
		// TODO item 97).
		NSTextField *signInTitle = label(@"Browser sign-in");
		signInTitle.font = [NSFont boldSystemFontOfSize:NSFont.systemFontSize];
		explain(@"While llama-swap requires an API key, its web UI asks a browser for one, then keeps it signed in with a "
		        @"cookie, until one of these limits ends it or the browser signs out.",
		        @[ signInTitle ]);
		NSArray *stops = [in[@"sessionStops"] isKindOfClass:[NSArray class]] ? in[@"sessionStops"] : @[];
		id version285 = in[@"sessionVersion"];
		c.sessionVersion = [version285 isKindOfClass:[NSNumber class]] ? [version285 integerValue] : 0;
		// A lifetime that's Never shows llama-swap's default when unticked.
		c.sessionIdle = [[LSLLifetime alloc] initWithStops:stops minutes:[in[@"sessionTTL"] integerValue] otherwise:7 * 24 * 60];
		c.sessionLife = [[LSLLifetime alloc] initWithStops:stops minutes:[in[@"sessionMaxLifetime"] integerValue] otherwise:30 * 24 * 60];
		c.sessionIdle.changed = c.sessionLife.changed = ^(LSLLifetime *moved) {
			[weak lifetimeChanged:moved];
		};
		NSTextField *idleLabel = label(@"Sign out when unused for:"), *lifeLabel = label(@"Sign out in any case after:");
		c.sessionLabels = @[ idleLabel, lifeLabel ];
		explain(@"A browser that hasn't used llama-swap's web UI for this long is signed out; using it renews the time. "
		        @"Never: no limit. llama-swap's default is 7 days.",
		        @[ idleLabel, c.sessionIdle.slider, c.sessionIdle.value, c.sessionIdle.never ]);
		explain(@"However much it's used, a browser is signed out this long after signing in. Never: no limit. "
		        @"llama-swap's default is 30 days. Never shorter than the time above: moving one past the other moves both.",
		        @[ lifeLabel, c.sessionLife.slider, c.sessionLife.value, c.sessionLife.never ]);
		NSGridView *lifetimes = grid(@[
			@[ idleLabel, row(@[ c.sessionIdle.slider, c.sessionIdle.value, c.sessionIdle.never ]) ],
			@[ lifeLabel, row(@[ c.sessionLife.slider, c.sessionLife.value, c.sessionLife.never ]) ],
		]);
		// A slider has no baseline to line the labels up with.
		lifetimes.rowAlignment = NSGridRowAlignmentNone;
		lifetimes.rowSpacing = 10;
		for (NSInteger i = 0; i < lifetimes.numberOfRows; i++) {
			[lifetimes rowAtIndex:i].yPlacement = NSGridCellPlacementCenter;
		}
		hugLabels(lifetimes);
		c.sessionKeep = checkbox(@"Keep browsers signed in when llama-swap restarts", in[@"sessionKeep"]);
		c.sessionKeep.target = c;
		c.sessionKeep.action = @selector(keepSignInChanged:);
		explain(@"Without this, llama-swap seals its sign-in cookies with a key it makes each time it starts, so every restart "
		        @"signs browsers out, the ones the app offers after a Save included. With it, llama-swap seals them with this "
		        @"secret, kept in your login keychain, and they stay signed in.",
		        @[ c.sessionKeep ]);
		c.sessionSecret = [NSSecureTextField textFieldWithString:string(in, @"sessionSecret")];
		c.sessionSecretPlain = [NSTextField textFieldWithString:string(in, @"sessionSecret")];
		for (NSTextField *f in @[ c.sessionSecret, c.sessionSecretPlain ]) {
			[f.widthAnchor constraintEqualToConstant:260].active = YES;
			f.delegate = c;
		}
		c.sessionSecretPlain.hidden = YES;
		c.sessionSecretLabel = label(@"Secret:");
		c.sessionGenerate = [NSButton buttonWithTitle:@"Generate" target:c action:@selector(generateSessionSecret:)];
		c.sessionShow = [NSButton buttonWithTitle:@"Show" target:c action:@selector(showSessionSecret:)];
		c.sessionCopy = [NSButton buttonWithTitle:@"Copy" target:c action:@selector(copySessionSecret:)];
		explain(@"At least 32 characters. llama-swaps given the same secret take each other's sign-ins. A new one signs "
		        @"every browser out once.",
		        @[ c.sessionSecretLabel, c.sessionSecret, c.sessionSecretPlain ]);
		explain(@"Makes a new random secret.", @[ c.sessionGenerate ]);
		NSView *secretRow = underTitle(row(@[ c.sessionSecretLabel, c.sessionSecret, c.sessionSecretPlain, c.sessionGenerate,
		                                      c.sessionShow, c.sessionCopy ]),
		                               c.sessionKeep);
		// The longest of its texts, for sizing the tab; signInChanged sets
		// the real one.
		c.sessionHint = hint(@"Needs Config folder: Managed by the app, on the General tab. Until then, llama-swap uses its own "
		                     @"config's ui.session, or its defaults: 7 days unused, 30 days in all, and signed out when it "
		                     @"restarts. llama-swap asks browsers to sign in only while it requires an API key.");
		NSStackView *signIn = column(@[ signInTitle, lifetimes, c.sessionKeep, secretRow, c.sessionHint ]);
		[signIn setCustomSpacing:16 afterView:lifetimes];
		[signIn setCustomSpacing:16 afterView:secretRow];

		// Peers.
		c.peers = [[LSLPeers alloc] initWithRows:in[@"peers"]];
		c.peers.timeoutDefaults = [in[@"peerTimeoutDefaults"] isKindOfClass:[NSDictionary class]] ? in[@"peerTimeoutDefaults"] : @{};
		c.peers.vars = c.vars;
		NSView *peersView = peersTab(c.peers);

		// The tabs, sized to fit the larger page: an alert sizes itself to
		// its accessory view's frame.
		NSTabView *tabs = [[NSTabView alloc] init];
		[tabs addTabViewItem:tab(@"general", @"General", general, YES)];
		[tabs addTabViewItem:tab(@"keys", @"API Keys", keysView, YES)];
		[tabs addTabViewItem:tab(@"secrets", @"Secrets", secrets, YES)];
		[tabs addTabViewItem:tab(@"peers", @"Peers", peersView, YES)];
		[tabs addTabViewItem:tab(@"security", @"Security", security, YES)];
		[tabs addTabViewItem:tab(@"signin", @"Sign-In", signIn, NO)];
		[tabs addTabViewItem:tab(@"logs", @"Logs", logs, NO)];
		[tabs addTabViewItem:tab(@"tweaks", @"Tweaks", tweaks, NO)];
		NSSize content = NSZeroSize;
		for (NSTabViewItem *item in tabs.tabViewItems) {
			NSSize s = item.view.fittingSize;
			content = NSMakeSize(MAX(content.width, s.width), MAX(content.height, s.height));
		}
		tabs.frame = NSMakeRect(0, 0, 100, 100);
		NSSize chrome = NSMakeSize(100 - tabs.contentRect.size.width, 100 - tabs.contentRect.size.height);
		// Whole points: the pages' fitting sizes can be fractional, and the
		// tab labels, centred across the top, then land between pixels and
		// look blurred.
		tabs.frame = NSMakeRect(0, 0, ceil(content.width + chrome.width), ceil(content.height + chrome.height));
		// The labels are centred: with an odd difference between their
		// width and the tab view's, they'd sit half a point off, so the
		// tab view is made a point wider.
		[tabs layoutSubtreeIfNeeded];
		for (NSView *v in tabs.subviews) {
			if ([v isKindOfClass:[NSSegmentedControl class]] && v.frame.origin.x != floor(v.frame.origin.x)) {
				tabs.frame = NSMakeRect(0, 0, tabs.frame.size.width + 1, tabs.frame.size.height);
			}
		}
		if (c.peers.peers.count > 0) {
			[c.peers.table selectRowIndexes:[NSIndexSet indexSetWithIndex:0] byExtendingSelection:NO];
		}
		[c.peers showSelected];
		if (c.keys.rows.count > 0) {
			[c.keys.table selectRowIndexes:[NSIndexSet indexSetWithIndex:0] byExtendingSelection:NO];
		}
		[c dirModeChanged:nil]; // and the keys' access
		[c httpsChanged];
		NSString *first = string(in, @"tab");
		if ([@[ @"keys", @"secrets", @"peers", @"security", @"signin", @"logs", @"tweaks" ] containsObject:first]) {
			[tabs selectTabViewItemWithIdentifier:first];
		}

		NSAlert *alert = [[NSAlert alloc] init];
		alert.messageText = @"Settings";
		NSString *problem = string(in, @"error");
		alert.informativeText = problem.length > 0
			? [NSString stringWithFormat:@"⚠︎ %@", problem]
			: [NSString stringWithFormat:@"Saved in %@", string(in, @"file").stringByAbbreviatingWithTildeInPath];
		alert.accessoryView = tabs;
		[alert addButtonWithTitle:@"Save"];   // the default: Return
		[alert addButtonWithTitle:@"Cancel"]; // Escape
		[alert layout];
		NSString *shown = tabs.selectedTabViewItem.identifier;
		alert.window.initialFirstResponder = [shown isEqual:@"keys"]      ? (NSView *)c.keys.table
		                                     : [shown isEqual:@"secrets"] ? (NSView *)c.vars.table
		                                     : [shown isEqual:@"peers"] ? (NSView *)c.peers.table
		                                     : [shown isEqual:@"security"] ? (NSView *)c.corsRestrict
		                                     : [shown isEqual:@"signin"] ? (NSView *)c.sessionIdle.slider
		                                     : [shown isEqual:@"logs"]  ? (NSView *)c.launcherLog
		                                     : [shown isEqual:@"tweaks"] ? (NSView *)clearAfter
		                                                                 : (NSView *)c.binary;
		// The Go side has already made the app active, at the user's click
		// (lsl_activate_for_user, TODO item 63); this request is for the
		// dialog shown again after a Save that didn't check out.
		[NSApp activate];
		// Only this app's key presses, and only while the dialog is open.
		id returnMonitor = [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskKeyDown handler:^NSEvent *(NSEvent *e) {
			return returnEdits(e);
		}];
		NSModalResponse r = lsl_run_modal(alert);
		[NSEvent removeMonitor:returnMonitor];
		res = r == NSAlertFirstButtonReturn ? 1 : 0; // Cancel, or closed by lsl_close_dialogs
		// Finish an edit still in progress in a table cell, so it counts.
		[alert.window makeFirstResponder:nil];

		NSDictionary *fields = @{
			@"binary" : c.binary.stringValue,
			@"config" : c.config.stringValue,
			@"listenHost" : c.listenHost.stringValue,
			@"listenPort" : c.listenPort.stringValue,
			@"env" : [c.env json],
			@"watchConfig" : watch.state == NSControlStateValueOn ? @YES : @NO,
			@"configDirMode" : c.dirMode.selectedItem.representedObject ?: @"off",
			@"configDir" : [c ownDirValue] ?: @"",
			@"manageApiKeys" : c.manageKeys.state == NSControlStateValueOn ? @YES : @NO,
			@"healthCheckSeconds" : seconds.stringValue,
			// @YES and @NO, not @(a == b): a boxed comparison is a number,
			// which becomes JSON 1 or 0, and Go won't decode that into a bool.
			@"healthCheckSkipWhenActive" : skip.state == NSControlStateValueOn ? @YES : @NO,
			@"autoStart" : autoStart.state == NSControlStateValueOn ? @YES : @NO,
			@"unloadOnGpuFault" : unloadFaulted.state == NSControlStateValueOn ? @YES : @NO,
			@"markUpdatedModels" : markUpdated.state == NSControlStateValueOn ? @YES : @NO,
			@"apiKeys" : [c.keys json],
			@"appApiKey" : c.appKey.selectedItem.representedObject ?: @"",
			@"secretEnv" : [c.vars json],
			@"peers" : [c.peers json],
			@"corsRestrict" : c.corsRestrict.state == NSControlStateValueOn ? @YES : @NO,
			@"corsOrigins" : c.corsOrigins.string,
			@"corsAllowCredentials" : c.corsCredentials.state == NSControlStateValueOn ? @YES : @NO,
			@"corsAllowPrivateNetwork" : c.corsPrivate.state == NSControlStateValueOn ? @YES : @NO,
			@"corsMaxAge" : c.corsMaxAge.stringValue,
			@"https" : c.httpsBox.state == NSControlStateValueOn ? @YES : @NO,
			@"httpsMadeByApp" : c.httpsSource.selectedTag == 1 ? @YES : @NO,
			@"httpsCertificate" : c.httpsCert.stringValue,
			@"httpsKey" : c.httpsKey.stringValue,
			@"httpsLinkHost" : c.httpsLink.stringValue,
			@"sessionTTL" : @(c.sessionIdle.current),
			@"sessionMaxLifetime" : @(c.sessionLife.current),
			@"sessionKeep" : c.sessionKeep.state == NSControlStateValueOn ? @YES : @NO,
			@"sessionSecret" : [c sessionSecretValue],
			@"launcherLog" : c.launcherLog.stringValue,
			@"llamaSwapLog" : c.logMode.selectedItem.representedObject ?: @"launcher",
			@"llamaSwapLogFile" : c.ownLog.stringValue,
			@"clipboardSeconds" : @(clearAfter.selectedTag),
			@"keepPausedOnRestart" : keepPaused.state == NSControlStateValueOn ? @YES : @NO,
			@"keepPausedOnAppRestart" : keepPausedApp.state == NSControlStateValueOn ? @YES : @NO,
			@"notifications" : c.notifications.state == NSControlStateValueOn ? @YES : @NO,
			@"checkForUpdates" : checkUpdates.state == NSControlStateValueOn ? @YES : @NO,
			@"restartOnUpdate" : c.restartOnUpdate.state == NSControlStateValueOn ? @YES : @NO,
			@"notifyOnUpdateRestart" : c.notifyOnRestart.state == NSControlStateValueOn ? @YES : @NO,
			@"wiredLimit" : c.wiredBox.state == NSControlStateValueOn ? @YES : @NO,
			@"wiredLimitGB" : c.wiredField.stringValue,
			@"tab" : tabs.selectedTabViewItem.identifier ?: @"general",
		};
		NSData *encoded = [NSJSONSerialization dataWithJSONObject:fields options:0 error:nil];
		out = strdup([[NSString alloc] initWithData:encoded encoding:NSUTF8StringEncoding].UTF8String);
	});
	*result = res;
	return out;
}
