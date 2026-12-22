// Turns the tile catalog into Kotlin constants for the Android clients: what each tile is called and says when empty.
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs';
import path from 'node:path';
import { parse } from 'yaml';

const [src, dst] = process.argv.slice(2);
const cat = parse(readFileSync(src, 'utf8'));
const q = (s) => JSON.stringify(s).replace(/\$/g, '\\$');
let kt = '// Generated from contracts/tiles.yaml. Do not edit.\npackage org.famlogic.core.home\n\n';
kt += '/** One setting a tile instance may carry: [type] is string, boolean, integer or choice; [options] pair a stored value with its label. */\ndata class TileSetting(val key: String, val label: String, val type: String, val default: String, val options: List<Pair<String, String>> = emptyList())\n\n';
kt += '/** [sizes] are columns x rows, such as "2x1", largest last as in the catalog. [source] says the tile offers the Data source setting. [essential] says, per size, what the tile shows there. */\ndata class TileInfo(val id: String, val label: String, val empty: String, val sizes: List<String>, val settings: List<TileSetting> = emptyList(), val source: Boolean = false, val essential: Map<String, String> = emptyMap())\n\n';
kt += 'object TileCatalog {\n    val tiles: List<TileInfo> = listOf(\n';
const setting = (x) => `TileSetting(${q(x.key)}, ${q(x.label)}, ${q(x.type)}, ${q(String(x.default ?? ''))}${x.options ? `, listOf(${x.options.map((o) => `${q(String(o.value))} to ${q(o.label)}`).join(', ')})` : ''})`;
kt += cat.tiles.map((t) => `        TileInfo(${q(t.id)}, ${q(t.label)}, ${q(t.empty)}, listOf(${t.sizes.map(q).join(', ')})${t.settings?.length ? `, listOf(${t.settings.map(setting).join(', ')})` : ''}${t.source ? ', source = true' : ''}${t.essential ? `, essential = mapOf(${Object.entries(t.essential).map(([k, v]) => `${q(String(k))} to ${q(String(v))}`).join(', ')})` : ''})`).join(',\n');
kt += '\n    )\n\n    fun find(id: String): TileInfo? = tiles.firstOrNull { it.id == id }\n}\n';
mkdirSync(path.dirname(dst), { recursive: true });
writeFileSync(dst, kt);
