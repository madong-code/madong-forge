<?php

/**
 * 校验 database/seeders/data/*.json 均为合法 JSON，并统计节点数（含子级）。
 * 用法：php scripts/validate_seed_data.php
 */

declare(strict_types=1);

$files = [
    'config/config.json',
    'dict/dict.json',
    'menu/admin.json',
    'menu/web.json',
];

$base = __DIR__ . '/../database/seeders/data/';

$walk = function ($node) use (&$walk, &$count) {
    if (!is_array($node)) {
        return;
    }
    $count++;
    if (!empty($node['children']) && is_array($node['children'])) {
        foreach ($node['children'] as $child) {
            $walk($child);
        }
    }
};

foreach ($files as $file) {
    $path = $base . $file;
    if (!is_file($path)) {
        echo $file, " MISSING\n";
        exit(1);
    }
    $data = json_decode(file_get_contents($path), true);
    if (!is_array($data)) {
        echo $file, " INVALID: ", json_last_error_msg(), "\n";
        exit(1);
    }
    $count = 0;
    foreach ($data as $item) {
        $walk($item);
    }
    $items = 0;
    if ($file === 'dict/dict.json') {
        foreach ($data as $group) {
            $items += is_array($group['items'] ?? null) ? count($group['items']) : 0;
        }
    }
    echo $file, " valid top=", count($data), " nodes=", $count, ($file === 'dict/dict.json' ? " dict_items={$items}" : ''), "\n";
}

echo "all seed data JSON valid.\n";
