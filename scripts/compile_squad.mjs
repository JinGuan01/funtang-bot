import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const solc = require('../frontend/node_modules/solc');

const root = path.resolve(path.dirname(new URL(import.meta.url).pathname), '..');
const solPath = path.join(root, 'contracts', 'FuntangSquad.sol');
const source = fs.readFileSync(solPath, 'utf8');

const input = {
  language: 'Solidity',
  sources: {
    'FuntangSquad.sol': { content: source },
  },
  settings: {
    evmVersion: 'cancun',
    optimizer: { enabled: true, runs: 200 },
    viaIR: true,
    outputSelection: {
      '*': {
        '': ['ast'],
        '*': [
          'abi',
          'evm.bytecode.object',
          'evm.deployedBytecode.object',
          'evm.deployedBytecode.immutableReferences',
        ],
      },
    },
  },
};

const output = JSON.parse(solc.compile(JSON.stringify(input)));
if (output.errors) {
  const fatal = output.errors.filter((e) => e.severity === 'error');
  for (const e of output.errors) {
    console.error(e.formattedMessage);
  }
  if (fatal.length > 0) {
    process.exit(1);
  }
}

const contract = output.contracts['FuntangSquad.sol'].FuntangSquad;
const ast = output.sources['FuntangSquad.sol'].ast;

// Map AST variable IDs to their Solidity names
const idToName = new Map();
function walk(node) {
  if (!node || typeof node !== 'object') return;
  if (node.nodeType === 'VariableDeclaration' && node.id && node.name) {
    idToName.set(String(node.id), node.name);
  }
  for (const v of Object.values(node)) {
    if (Array.isArray(v)) v.forEach(walk);
    else if (v && typeof v === 'object') walk(v);
  }
}
walk(ast);

const immRefs = contract.evm.deployedBytecode.immutableReferences || {};
const immMap = {};
for (const [astId, refs] of Object.entries(immRefs)) {
  const name = idToName.get(astId);
  if (!name) {
    throw new Error(`Unknown immutable AST ID ${astId}`);
  }
  immMap[name] = refs.map((r) => r.start);
}

const abiJson = JSON.stringify(contract.abi);
const bytecode = '0x' + contract.evm.bytecode.object;
const runtime = '0x' + contract.evm.deployedBytecode.object;

const immEntries = Object.entries(immMap)
  .sort(([a], [b]) => a.localeCompare(b))
  .map(([k, offsets]) => `\t${JSON.stringify(k)}: {${offsets.join(', ')}},`)
  .join('\n');

const goSrc = `package main

const squadABI = \`${abiJson}\`

const squadBytecode = "${bytecode}"

const squadRuntime = "${runtime}"

var squadImmutables = map[string][]int{
${immEntries}
}
`;

fs.writeFileSync(path.join(root, 'squad_gen.go'), goSrc, 'utf8');
console.log(
  `Generated squad_gen.go (ABI=${abiJson.length}B, init=${bytecode.length / 2}B, runtime=${runtime.length / 2}B, immutables=${Object.keys(immMap).join(', ')})`
);
