// Copyright 2022 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.


// eslint-disable-next-line no-undef
module.exports = {
    'env': {
        'browser': true,
        'es2021': true,
    },
    'extends': [
        'eslint:recommended',
        'plugin:react/recommended',
        'google',
        'plugin:@typescript-eslint/recommended',
        'prettier',
        'plugin:jest/recommended',
        'plugin:import/recommended',
        'plugin:import/typescript'
    ],
    'settings': {
        'react': {
            'version': 'detect'
        }
    },
    'parser': '@typescript-eslint/parser',
    'parserOptions': {
        'ecmaFeatures': {
            'jsx': true,
        },
        'ecmaVersion': 'latest',
        'sourceType': 'module',
    },
    'plugins': [
        'react',
        '@typescript-eslint',
        'prettier',
        'jest',
    ],
    'rules': {
        'quotes': ['error','single'],
        'indent': 'off',
        '@typescript-eslint/indent': ['error'],
        'react/jsx-indent': [
            2,
            4,
            {
                checkAttributes: true,
                indentLogicalExpressions: true
            }
        ],
        'react/jsx-indent-props': ['error'],
        'semi': ['error', 'always'],
        'object-curly-spacing': ['error', 'always', { 'objectsInObjects': true }],
        'require-jsdoc': 0,
        'import/order': ['error'],
        'no-trailing-spaces': 'error',
        'no-console': ['error', { allow: ['error'] }]
    },
};
