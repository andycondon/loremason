// Reads JavaScript files for the Go package tsread. It takes the path of the
// TypeScript compiler's library as its argument and the sources as JSON on
// stdin, and prints one jssymbols.File per source as JSON. It reads no source
// file from disk.
'use strict';
const fs = require('fs');
const path = require('path').posix;
const ts = require(process.argv[1]);

const sources = JSON.parse(fs.readFileSync(0, 'utf8')) || [];
const root = '/src';
const names = new Map(); // a file's path in the program -> its source's name
const texts = new Map(); // a file's path in the program -> its text
for (const s of sources) {
  const file = path.join(root, s.Name);
  names.set(file, s.Name);
  texts.set(file, s.Text);
}

const options = {
  allowJs: true,
  noEmit: true,
  noLib: true,
  types: [],
  target: ts.ScriptTarget.Latest,
  module: ts.ModuleKind.ESNext,
  // Each file has its own scope, with or without an import or export.
  moduleDetection: ts.ModuleDetectionKind.Force,
};

// resolve finds the source that an import or re-export names. require and
// import() aren't followed.
function resolve(literal, containing) {
  const from = literal.parent;
  const spec = literal.text;
  if (!from || !(ts.isImportDeclaration(from) || ts.isExportDeclaration(from)) || !/^\.\.?(\/|$)/.test(spec)) {
    return {resolvedModule: undefined};
  }
  const base = path.join(path.dirname(containing), spec);
  const found = [base, base + '.js', base + '.mjs', base + '/index.js', base + '/index.mjs']
    .find((file) => texts.has(file));
  if (!found) return {resolvedModule: undefined};
  return {resolvedModule: {resolvedFileName: found, extension: path.extname(found)}};
}

const host = {
  getSourceFile: (file, version) =>
    texts.has(file) ? ts.createSourceFile(file, texts.get(file), version, true, ts.ScriptKind.JS) : undefined,
  getDefaultLibFileName: () => 'lib.d.ts',
  writeFile: () => {},
  getCurrentDirectory: () => root,
  getCanonicalFileName: (file) => file,
  useCaseSensitiveFileNames: () => true,
  getNewLine: () => '\n',
  fileExists: (file) => texts.has(file),
  readFile: (file) => texts.get(file),
  resolveModuleNameLiterals: (literals, containing) => literals.map((l) => resolve(l, containing)),
};

const program = ts.createProgram([...texts.keys()], options, host);
const checker = program.getTypeChecker();

const refs = new Map(); // a listed declaration's node -> the Refs to its names
const lineFeeds = new Map(); // a source file -> the positions of its line feeds

function hasModifier(node, kind) {
  return (node.modifiers || []).some((m) => m.kind === kind);
}

// boundNames returns the names a variable declaration binds, each with the
// node that declares it.
function boundNames(node) {
  if (!node.name) return [];
  if (ts.isIdentifier(node.name)) return [[node.name.text, node]];
  return node.name.elements.filter(ts.isBindingElement).flatMap(boundNames);
}

// head returns a function's or class's text up to end, without export.
function head(sf, node, end) {
  let text = '';
  let from = node.getStart(sf);
  for (const m of node.modifiers || []) {
    if (m.kind !== ts.SyntaxKind.ExportKeyword && m.kind !== ts.SyntaxKind.DefaultKeyword) continue;
    text += sf.text.slice(from, m.getStart(sf));
    from = ts.skipTrivia(sf.text, m.end);
  }
  return (text + sf.text.slice(from, end)).trim();
}

function parameters(sf, value) {
  while (value && ts.isParenthesizedExpression(value)) value = value.expression;
  if (!value || !(ts.isArrowFunction(value) || ts.isFunctionExpression(value))) return '';
  return '(' + value.parameters.map((p) => p.getText(sf)).join(', ') + ')';
}

// lineAt returns the line of sf that holds the position, counted from 1. Only a
// line feed ends a line, as in an editor: the compiler's own lines also end at
// U+2028 and the like.
function lineAt(sf, position) {
  let feeds = lineFeeds.get(sf);
  if (!feeds) {
    feeds = [];
    for (let at = sf.text.indexOf('\n'); at >= 0; at = sf.text.indexOf('\n', at + 1)) feeds.push(at);
    lineFeeds.set(sf, feeds);
  }
  // The line feeds before the position, by binary search.
  let low = 0;
  let high = feeds.length;
  while (low < high) {
    const middle = (low + high) >> 1;
    if (feeds[middle] < position) low = middle + 1;
    else high = middle;
  }
  return low + 1;
}

// commented returns where a statement starts, counting the comments directly
// above it: those with no blank line below them.
function commented(sf, statement) {
  let start = statement.getStart(sf);
  const comments = ts.getLeadingCommentRanges(sf.text, statement.pos) || [];
  for (let i = comments.length - 1; i >= 0; i--) {
    if (lineAt(sf, start) - lineAt(sf, comments[i].end) > 1) break;
    start = comments[i].pos;
  }
  return start;
}

// declarations returns what a top-level statement declares, each with the
// nodes whose uses are its own. A statement that declares nothing gives none.
function declarations(sf, file, statement) {
  // decl's lines run from start to the end of last.
  const decl = (name, kind, signature, node, start, last) => ({
    Name: name, Kind: kind, Signature: signature, Text: node.getText(sf),
    First: lineAt(sf, start), Last: lineAt(sf, last.end - 1), Uses: [],
  });
  const listed = (node, name) => {
    if (!refs.has(node)) refs.set(node, []);
    refs.get(node).push({File: file, Name: name});
  };

  const isFunction = ts.isFunctionDeclaration(statement);
  if (isFunction || ts.isClassDeclaration(statement)) {
    let name = statement.name && statement.name.text;
    if (!statement.name && hasModifier(statement, ts.SyntaxKind.DefaultKeyword)) name = 'default';
    if (!name) return [];
    const body = isFunction
      ? statement.body
      : statement.getChildren(sf).find((c) => c.kind === ts.SyntaxKind.OpenBraceToken);
    const signature = head(sf, statement, body ? body.getStart(sf) : statement.end);
    listed(statement, name);
    return [{decl: decl(name, isFunction ? 'function' : 'class', signature, statement, commented(sf, statement), statement), node: statement}];
  }

  if (!ts.isVariableStatement(statement)) return [];
  const flags = statement.declarationList.flags;
  let keyword = 'var';
  if (flags & (ts.NodeFlags.Const | ts.NodeFlags.Using)) keyword = 'const';
  else if (flags & ts.NodeFlags.Let) keyword = 'let';
  const all = statement.declarationList.declarations;
  return all.flatMap((node, i) =>
    boundNames(node).filter(([name]) => name).map(([name, binding]) => {
      const params = binding === node ? parameters(sf, node.initializer) : '';
      listed(binding, name);
      let start = node.getStart(sf);
      if (i === 0) start = commented(sf, statement);
      const last = all.length === 1 ? statement : node;
      return {decl: decl(name, keyword, keyword + ' ' + name + params, node, start, last), node};
    }));
}

// referred returns the Refs that an identifier is a use of.
function referred(id) {
  const parent = id.parent;
  let symbol;
  // In {other} = value, other also names the property it takes from value.
  if (ts.isBindingElement(parent) && parent.name === id && ts.isObjectBindingPattern(parent.parent) &&
      !parent.propertyName && !parent.dotDotDotToken) {
    symbol = checker.getTypeAtLocation(parent.parent).getProperty(id.text);
    // A value of unknown type takes its properties from the pattern itself.
    if (symbol && (symbol.declarations || []).includes(parent)) return [];
  } else if (parent.name === id && (ts.isFunctionDeclaration(parent) || ts.isClassDeclaration(parent) ||
      ts.isVariableDeclaration(parent) || ts.isBindingElement(parent))) {
    return []; // A declaration's own name isn't a use of it.
  } else if (ts.isShorthandPropertyAssignment(parent) && parent.name === id) {
    symbol = checker.getShorthandAssignmentValueSymbol(parent);
  } else {
    symbol = checker.getSymbolAtLocation(id);
  }
  const own = (s) => ((s && s.declarations) || []).flatMap((d) => refs.get(d) || []);
  const found = own(symbol);
  if (found.length === 0 && symbol && symbol.flags & ts.SymbolFlags.Alias) {
    return own(checker.getAliasedSymbol(symbol));
  }
  return found;
}

// uses adds to into the Refs of every reference in node, in source order. It
// keeps its own stack: a long expression makes a tree too deep to recurse over.
function uses(node, into) {
  const todo = [node];
  while (todo.length > 0) {
    const next = todo.pop();
    if (ts.isImportDeclaration(next) || ts.isExportDeclaration(next)) continue;
    if (ts.isExportAssignment(next) && ts.isIdentifier(next.expression)) continue;
    if (ts.isIdentifier(next)) into.push(...referred(next));
    const children = [];
    ts.forEachChild(next, (child) => {
      children.push(child);
    });
    // The last one pushed is looked at first.
    for (let i = children.length - 1; i >= 0; i--) todo.push(children[i]);
  }
}

// Every declaration is listed before any use is looked for.
const files = sources.map((s) => {
  const sf = program.getSourceFile(path.join(root, s.Name));
  const declared = [];
  const outside = [];
  for (const statement of sf.statements) {
    const found = declarations(sf, s.Name, statement);
    if (found.length > 0) declared.push(...found);
    else if (!ts.isEmptyStatement(statement)) outside.push(statement);
  }
  return {sf, name: s.Name, declared, outside};
});

process.stdout.write(JSON.stringify(files.map(({sf, name, declared, outside}) => {
  for (const {decl, node} of declared) uses(node, decl.Uses);
  const code = {Text: outside.map((s) => s.getText(sf)).join('\n'), Uses: []};
  for (const statement of outside) uses(statement, code.Uses);
  return {Name: name, Decls: declared.map((d) => d.decl), Outside: code};
})));
