// Turns the tile catalog into Kotlin constants for the Android clients: what each tile is called and says when empty.
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs';
import path from 'node:path';
import { parse } from 'yaml';

const [src, dst] = process.argv.slice(2);
const cat = parse(readFileSync(src, 'utf8'));
const q = (s) => JSON.stringify(s).replace(/\$/g, '\\$');
let kt = '// Generated from contracts/tiles.yaml. Do not edit.\npackage org.famlogic.core.home\n\n';
kt += 'data class TileInfo(val id: String, val label: String, val empty: String)\n\n';
kt += 'object TileCatalog {\n    val tiles: List<TileInfo> = listOf(\n';
kt += cat.tiles.map((t) => `        TileInfo(${q(t.id)}, ${q(t.label)}, ${q(t.empty)})`).join(',\n');
kt += '\n    )\n\n    fun find(id: String): TileInfo? = tiles.firstOrNull { it.id == id }\n}\n';
mkdirSync(path.dirname(dst), { recursive: true });
writeFileSync(dst, kt);
