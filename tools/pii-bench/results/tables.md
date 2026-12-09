
### Overall (all 300 messages)

| System | Binary recall | Binary precision | Span recall | Span recall, type must match | Span precision | p50 ms | p95 ms | RSS MB |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Go layer 1 rules (regex only) | 82.0 | 100.0 | 50.5 | 50.5 | 100.0 | <1 | <1 | - |
| Ramosh99 mixcode XLM-R [fp32] | 100.0 | 56.6 | 99.0 | 72.4 | 65.1 | 27 | 42 | 1090 |
| Ramosh99 mixcode XLM-R [onnx32] | 100.0 | 56.6 | 99.0 | 72.4 | 65.1 | 53 | 91 | 2671 |
| Ramosh99 mixcode XLM-R [int8] | 100.0 | 56.8 | 95.3 | 68.7 | 66.4 | 7 | 10 | 1539 |
| Ramosh99 mixcode XLM-R [int8pc] | 100.0 | 57.0 | 96.6 | 71.4 | 65.8 | 7 | 9 | 1536 |
| exentai Tamil NER [fp32] | 42.7 | 74.4 | 15.2 | 14.1 | 69.4 | 28 | 39 | 829 |
| exentai Tamil NER [int8] | 43.3 | 71.4 | 16.2 | 13.8 | 69.7 | 6 | 10 | 777 |
| IndicNER (mirror) [fp32] | 55.3 | 70.9 | 16.5 | 14.5 | 60.1 | 25 | 34 | 830 |
| IndicNER (mirror) [int8] | 49.3 | 69.2 | 14.1 | 13.5 | 63.5 | 7 | 10 | 783 |
| MiniLM-L6 PII [fp32] | 79.3 | 56.4 | 42.4 | 36.7 | 38.9 | 4 | 5 | 497 |
| MiniLM-L6 PII [int8] | 82.7 | 59.0 | 38.7 | 35.0 | 47.0 | 2 | 3 | 530 |
| piiranha (reference, NC licence) [fp32] | 96.0 | 85.2 | 58.2 | 54.2 | 90.1 | 69 | 107 | 1051 |
| GLiNER multi-pii-v1 [fp32] | 90.7 | 92.5 | 70.7 | 64.3 | 92.0 | 121 | 167 | 1866 |
| GLiNER knowledgator pii-base [fp32] | 70.0 | 69.1 | 59.9 | 58.9 | 64.3 | 89 | 134 | 1143 |
| GLiNER knowledgator pii-base [int8] | 69.3 | 72.7 | 56.6 | 49.2 | 73.0 | 18 | 33 | 814 |
| GLiNER nullpii (ONNX) [int8] | 84.0 | 62.7 | 64.0 | 49.2 | 65.9 | 60 | 102 | 2276 |
| GLiNER2 fastino PII-multi [fp32] | 99.3 | 94.9 | 86.5 | 84.8 | 96.8 | 104 | 125 | 1744 |
| L1 + Ramosh99 mixcode XLM-R [fp32] | 100.0 | 56.6 | 99.3 | 93.9 | 73.1 | 27 | 42 | 1090 |
| L1 + Ramosh99 mixcode XLM-R [int8] | 100.0 | 56.8 | 96.3 | 91.9 | 74.2 | 7 | 10 | 1539 |
| L1 + exentai Tamil NER [fp32] | 90.0 | 86.0 | 65.7 | 64.6 | 85.0 | 28 | 39 | 829 |
| L1 + exentai Tamil NER [int8] | 90.0 | 83.9 | 66.7 | 64.3 | 84.6 | 6 | 10 | 777 |
| L1 + IndicNER (mirror) [fp32] | 94.7 | 80.7 | 67.0 | 65.0 | 70.0 | 25 | 34 | 830 |
| L1 + IndicNER (mirror) [int8] | 93.3 | 80.9 | 64.6 | 64.0 | 73.9 | 7 | 10 | 783 |
| L1 + piiranha (reference, NC licence) [fp32] | 98.7 | 85.5 | 81.8 | 79.5 | 93.1 | 69 | 107 | 1051 |
| L1 + GLiNER multi-pii-v1 [fp32] | 98.7 | 93.1 | 79.8 | 79.8 | 95.0 | 121 | 167 | 1866 |
| L1 + GLiNER knowledgator pii-base [fp32] | 94.0 | 75.0 | 76.1 | 76.1 | 76.8 | 89 | 134 | 1143 |
| L1 + GLiNER knowledgator pii-base [int8] | 92.7 | 78.1 | 75.8 | 75.4 | 83.5 | 18 | 33 | 814 |
| L1 + GLiNER nullpii (ONNX) [int8] | 96.7 | 65.9 | 78.1 | 77.1 | 77.4 | 60 | 102 | 2276 |
| L1 + GLiNER2 fastino PII-multi [fp32] | 100.0 | 94.9 | 90.2 | 90.2 | 97.9 | 104 | 125 | 1744 |
| Ensemble: Ramosh XLM-R + exentai on Tamil script [int8] | 100.0 | 56.8 | 97.0 | 70.7 | 68.9 | 13 | 20 | 1539 |
| Ensemble: Ramosh XLM-R + IndicNER on Tamil script [int8] | 100.0 | 56.8 | 96.6 | 70.0 | 69.5 | 13 | 20 | 1539 |
| L1 + ensemble (Ramosh + exentai on Tamil) [int8] | 100.0 | 56.8 | 98.0 | 93.9 | 75.6 | 13 | 20 | 1539 |
| Ensemble: Ramosh XLM-R + exentai on Tamil script [fp32] | 100.0 | 56.6 | 99.0 | 73.7 | 67.8 | 55 | 80 | 1090 |
| Ensemble: Ramosh XLM-R + IndicNER on Tamil script [fp32] | 100.0 | 56.6 | 99.0 | 72.7 | 68.1 | 52 | 76 | 1090 |
| L1 + ensemble (Ramosh + exentai on Tamil) [fp32] | 100.0 | 56.6 | 99.3 | 95.3 | 74.7 | 55 | 80 | 1090 |
| BINARY PuxAI PII-Binary-Filter [fp32] @0.5 | 100.0 | 50.0 | 0.0 | 0.0 | n/a | 13 | 17 | 581 |
| BINARY PuxAI PII-Binary-Filter [fp32] @0.05 | 100.0 | 50.0 | 0.0 | 0.0 | n/a | 13 | 17 | 581 |
| BINARY PuxAI PII-Binary-Filter [int8] @0.5 | 100.0 | 50.0 | 0.0 | 0.0 | n/a | 3 | 5 | 692 |
| BINARY PuxAI PII-Binary-Filter [int8] @0.05 | 100.0 | 50.0 | 0.0 | 0.0 | n/a | 3 | 5 | 692 |
| BINARY PuxAI Binary-Filter-Hard [fp32] @0.5 | 98.7 | 50.0 | 0.0 | 0.0 | n/a | 38 | 46 | 659 |
| BINARY PuxAI Binary-Filter-Hard [fp32] @0.05 | 100.0 | 50.0 | 0.0 | 0.0 | n/a | 38 | 46 | 659 |
| BINARY PuxAI Binary-Filter-Hard [int8] @0.5 | 100.0 | 50.0 | 0.0 | 0.0 | n/a | 7 | 10 | 967 |
| BINARY PuxAI Binary-Filter-Hard [int8] @0.05 | 100.0 | 50.0 | 0.0 | 0.0 | n/a | 7 | 10 | 967 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [fp32] @0.5 | 34.0 | 75.0 | 0.0 | 0.0 | n/a | 125 | 443 | 684 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [fp32] @0.05 | 69.3 | 52.3 | 0.0 | 0.0 | n/a | 125 | 443 | 684 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [int8] @0.5 | 32.7 | 65.3 | 0.0 | 0.0 | n/a | 8 | 21 | 1018 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [int8] @0.05 | 90.7 | 50.7 | 0.0 | 0.0 | n/a | 8 | 21 | 1018 |
| BINARY agentlans multilingual-e5-small [fp32] @0.5 | 86.7 | 90.9 | 0.0 | 0.0 | n/a | 8 | 9 | 719 |
| BINARY agentlans multilingual-e5-small [fp32] @0.05 | 89.3 | 88.7 | 0.0 | 0.0 | n/a | 8 | 9 | 719 |
| BINARY agentlans multilingual-e5-small [int8] @0.5 | 73.3 | 94.0 | 0.0 | 0.0 | n/a | 2 | 3 | 1271 |
| BINARY agentlans multilingual-e5-small [int8] @0.05 | 78.7 | 94.4 | 0.0 | 0.0 | n/a | 2 | 3 | 1271 |
| BINARY OWN e5-small fine-tune [fp32] @0.5 | 98.7 | 96.1 | 0.0 | 0.0 | n/a | 7 | 9 | 713 |
| BINARY OWN e5-small fine-tune [fp32] @0.05 | 99.3 | 93.7 | 0.0 | 0.0 | n/a | 7 | 9 | 713 |
| BINARY OWN e5-small fine-tune [int8] @0.5 | 97.3 | 94.8 | 0.0 | 0.0 | n/a | 2 | 3 | 1271 |
| BINARY OWN e5-small fine-tune [int8] @0.05 | 98.0 | 94.2 | 0.0 | 0.0 | n/a | 2 | 3 | 1271 |
| BINARY OWN XLM-R base fine-tune [fp32] @0.5 | 100.0 | 90.9 | 0.0 | 0.0 | n/a | 27 | 40 | 979 |
| BINARY OWN XLM-R base fine-tune [fp32] @0.05 | 100.0 | 90.4 | 0.0 | 0.0 | n/a | 27 | 40 | 979 |
| BINARY OWN XLM-R base fine-tune [onnx32] @0.5 | 100.0 | 90.9 | 0.0 | 0.0 | n/a | 15 | 21 | 4035 |
| BINARY OWN XLM-R base fine-tune [onnx32] @0.05 | 100.0 | 90.4 | 0.0 | 0.0 | n/a | 15 | 21 | 4035 |
| BINARY OWN XLM-R base fine-tune [int8] @0.5 | 100.0 | 93.8 | 0.0 | 0.0 | n/a | 5 | 7 | 1500 |
| BINARY OWN XLM-R base fine-tune [int8] @0.05 | 100.0 | 93.8 | 0.0 | 0.0 | n/a | 5 | 7 | 1500 |
| BINARY OWN LaBSE + logistic [fp32] @0.5 | 98.0 | 86.5 | 0.0 | 0.0 | n/a | 26 | 32 | 1048 |
| BINARY OWN LaBSE + logistic [fp32] @0.05 | 100.0 | 78.5 | 0.0 | 0.0 | n/a | 26 | 32 | 1048 |

### Binary 'contains PII' recall by language (%)

| System | en | si | ta | singlish | tanglish |
| --- | --- | --- | --- | --- | --- |
| Go layer 1 rules (regex only) | 90.0 | 80.0 | 80.0 | 70.0 | 90.0 |
| Ramosh99 mixcode XLM-R [fp32] | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| Ramosh99 mixcode XLM-R [onnx32] | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| Ramosh99 mixcode XLM-R [int8] | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| Ramosh99 mixcode XLM-R [int8pc] | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| exentai Tamil NER [fp32] | 60.0 | 3.3 | 53.3 | 60.0 | 36.7 |
| exentai Tamil NER [int8] | 60.0 | 3.3 | 53.3 | 60.0 | 40.0 |
| IndicNER (mirror) [fp32] | 60.0 | 16.7 | 56.7 | 83.3 | 60.0 |
| IndicNER (mirror) [int8] | 56.7 | 6.7 | 56.7 | 80.0 | 46.7 |
| MiniLM-L6 PII [fp32] | 93.3 | 70.0 | 56.7 | 100.0 | 76.7 |
| MiniLM-L6 PII [int8] | 90.0 | 76.7 | 66.7 | 100.0 | 80.0 |
| piiranha (reference, NC licence) [fp32] | 100.0 | 90.0 | 100.0 | 90.0 | 100.0 |
| GLiNER multi-pii-v1 [fp32] | 100.0 | 86.7 | 73.3 | 100.0 | 93.3 |
| GLiNER knowledgator pii-base [fp32] | 90.0 | 33.3 | 33.3 | 100.0 | 93.3 |
| GLiNER knowledgator pii-base [int8] | 93.3 | 46.7 | 36.7 | 96.7 | 73.3 |
| GLiNER nullpii (ONNX) [int8] | 100.0 | 60.0 | 70.0 | 93.3 | 96.7 |
| GLiNER2 fastino PII-multi [fp32] | 100.0 | 96.7 | 100.0 | 100.0 | 100.0 |
| L1 + Ramosh99 mixcode XLM-R [fp32] | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| L1 + Ramosh99 mixcode XLM-R [int8] | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| L1 + exentai Tamil NER [fp32] | 100.0 | 80.0 | 90.0 | 80.0 | 100.0 |
| L1 + exentai Tamil NER [int8] | 100.0 | 80.0 | 90.0 | 80.0 | 100.0 |
| L1 + IndicNER (mirror) [fp32] | 100.0 | 86.7 | 90.0 | 96.7 | 100.0 |
| L1 + IndicNER (mirror) [int8] | 100.0 | 86.7 | 90.0 | 93.3 | 96.7 |
| L1 + piiranha (reference, NC licence) [fp32] | 100.0 | 100.0 | 100.0 | 93.3 | 100.0 |
| L1 + GLiNER multi-pii-v1 [fp32] | 100.0 | 96.7 | 96.7 | 100.0 | 100.0 |
| L1 + GLiNER knowledgator pii-base [fp32] | 100.0 | 83.3 | 86.7 | 100.0 | 100.0 |
| L1 + GLiNER knowledgator pii-base [int8] | 100.0 | 80.0 | 83.3 | 100.0 | 100.0 |
| L1 + GLiNER nullpii (ONNX) [int8] | 100.0 | 90.0 | 96.7 | 96.7 | 100.0 |
| L1 + GLiNER2 fastino PII-multi [fp32] | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| Ensemble: Ramosh XLM-R + exentai on Tamil script [int8] | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| Ensemble: Ramosh XLM-R + IndicNER on Tamil script [int8] | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| L1 + ensemble (Ramosh + exentai on Tamil) [int8] | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| Ensemble: Ramosh XLM-R + exentai on Tamil script [fp32] | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| Ensemble: Ramosh XLM-R + IndicNER on Tamil script [fp32] | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| L1 + ensemble (Ramosh + exentai on Tamil) [fp32] | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| BINARY PuxAI PII-Binary-Filter [fp32] @0.5 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| BINARY PuxAI PII-Binary-Filter [fp32] @0.05 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| BINARY PuxAI PII-Binary-Filter [int8] @0.5 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| BINARY PuxAI PII-Binary-Filter [int8] @0.05 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| BINARY PuxAI Binary-Filter-Hard [fp32] @0.5 | 100.0 | 100.0 | 100.0 | 96.7 | 96.7 |
| BINARY PuxAI Binary-Filter-Hard [fp32] @0.05 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| BINARY PuxAI Binary-Filter-Hard [int8] @0.5 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| BINARY PuxAI Binary-Filter-Hard [int8] @0.05 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [fp32] @0.5 | 0.0 | 50.0 | 53.3 | 60.0 | 6.7 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [fp32] @0.05 | 50.0 | 90.0 | 100.0 | 80.0 | 26.7 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [int8] @0.5 | 0.0 | 43.3 | 40.0 | 63.3 | 16.7 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [int8] @0.05 | 76.7 | 100.0 | 100.0 | 96.7 | 80.0 |
| BINARY agentlans multilingual-e5-small [fp32] @0.5 | 96.7 | 90.0 | 90.0 | 76.7 | 80.0 |
| BINARY agentlans multilingual-e5-small [fp32] @0.05 | 96.7 | 96.7 | 96.7 | 76.7 | 80.0 |
| BINARY agentlans multilingual-e5-small [int8] @0.5 | 93.3 | 63.3 | 80.0 | 56.7 | 73.3 |
| BINARY agentlans multilingual-e5-small [int8] @0.05 | 96.7 | 70.0 | 80.0 | 70.0 | 76.7 |
| BINARY OWN e5-small fine-tune [fp32] @0.5 | 100.0 | 100.0 | 100.0 | 100.0 | 93.3 |
| BINARY OWN e5-small fine-tune [fp32] @0.05 | 100.0 | 100.0 | 100.0 | 100.0 | 96.7 |
| BINARY OWN e5-small fine-tune [int8] @0.5 | 100.0 | 100.0 | 96.7 | 100.0 | 90.0 |
| BINARY OWN e5-small fine-tune [int8] @0.05 | 100.0 | 100.0 | 100.0 | 100.0 | 90.0 |
| BINARY OWN XLM-R base fine-tune [fp32] @0.5 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| BINARY OWN XLM-R base fine-tune [fp32] @0.05 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| BINARY OWN XLM-R base fine-tune [onnx32] @0.5 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| BINARY OWN XLM-R base fine-tune [onnx32] @0.05 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| BINARY OWN XLM-R base fine-tune [int8] @0.5 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| BINARY OWN XLM-R base fine-tune [int8] @0.05 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| BINARY OWN LaBSE + logistic [fp32] @0.5 | 100.0 | 100.0 | 100.0 | 96.7 | 93.3 |
| BINARY OWN LaBSE + logistic [fp32] @0.05 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |

### Binary precision by language (%)

| System | en | si | ta | singlish | tanglish |
| --- | --- | --- | --- | --- | --- |
| Go layer 1 rules (regex only) | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| Ramosh99 mixcode XLM-R [fp32] | 54.5 | 55.6 | 57.7 | 54.5 | 61.2 |
| Ramosh99 mixcode XLM-R [onnx32] | 54.5 | 55.6 | 57.7 | 54.5 | 61.2 |
| Ramosh99 mixcode XLM-R [int8] | 54.5 | 55.6 | 57.7 | 55.6 | 61.2 |
| Ramosh99 mixcode XLM-R [int8pc] | 54.5 | 55.6 | 57.7 | 56.6 | 61.2 |
| exentai Tamil NER [fp32] | 75.0 | 100.0 | 94.1 | 54.5 | 100.0 |
| exentai Tamil NER [int8] | 81.8 | 100.0 | 88.9 | 47.4 | 100.0 |
| IndicNER (mirror) [fp32] | 78.3 | 100.0 | 81.0 | 55.6 | 78.3 |
| IndicNER (mirror) [int8] | 77.3 | 100.0 | 81.0 | 55.8 | 73.7 |
| MiniLM-L6 PII [fp32] | 54.9 | 56.8 | 58.6 | 50.8 | 65.7 |
| MiniLM-L6 PII [int8] | 54.0 | 59.0 | 64.5 | 55.6 | 66.7 |
| piiranha (reference, NC licence) [fp32] | 85.7 | 84.4 | 88.2 | 73.0 | 96.8 |
| GLiNER multi-pii-v1 [fp32] | 96.8 | 86.7 | 91.7 | 88.2 | 100.0 |
| GLiNER knowledgator pii-base [fp32] | 71.1 | 76.9 | 76.9 | 52.6 | 90.3 |
| GLiNER knowledgator pii-base [int8] | 84.8 | 82.4 | 64.7 | 56.9 | 88.0 |
| GLiNER nullpii (ONNX) [int8] | 61.2 | 51.4 | 60.0 | 65.1 | 74.4 |
| GLiNER2 fastino PII-multi [fp32] | 93.8 | 100.0 | 93.8 | 93.8 | 93.8 |
| L1 + Ramosh99 mixcode XLM-R [fp32] | 54.5 | 55.6 | 57.7 | 54.5 | 61.2 |
| L1 + Ramosh99 mixcode XLM-R [int8] | 54.5 | 55.6 | 57.7 | 55.6 | 61.2 |
| L1 + exentai Tamil NER [fp32] | 83.3 | 100.0 | 96.4 | 61.5 | 100.0 |
| L1 + exentai Tamil NER [int8] | 88.2 | 100.0 | 93.1 | 54.5 | 100.0 |
| L1 + IndicNER (mirror) [fp32] | 85.7 | 100.0 | 87.1 | 59.2 | 85.7 |
| L1 + IndicNER (mirror) [int8] | 85.7 | 100.0 | 87.1 | 59.6 | 85.3 |
| L1 + piiranha (reference, NC licence) [fp32] | 85.7 | 85.7 | 88.2 | 73.7 | 96.8 |
| L1 + GLiNER multi-pii-v1 [fp32] | 96.8 | 87.9 | 93.5 | 88.2 | 100.0 |
| L1 + GLiNER knowledgator pii-base [fp32] | 73.2 | 89.3 | 89.7 | 52.6 | 90.9 |
| L1 + GLiNER knowledgator pii-base [int8] | 85.7 | 88.9 | 80.6 | 57.7 | 90.9 |
| L1 + GLiNER nullpii (ONNX) [int8] | 61.2 | 61.4 | 67.4 | 65.9 | 75.0 |
| L1 + GLiNER2 fastino PII-multi [fp32] | 93.8 | 100.0 | 93.8 | 93.8 | 93.8 |
| Ensemble: Ramosh XLM-R + exentai on Tamil script [int8] | 54.5 | 55.6 | 57.7 | 55.6 | 61.2 |
| Ensemble: Ramosh XLM-R + IndicNER on Tamil script [int8] | 54.5 | 55.6 | 57.7 | 55.6 | 61.2 |
| L1 + ensemble (Ramosh + exentai on Tamil) [int8] | 54.5 | 55.6 | 57.7 | 55.6 | 61.2 |
| Ensemble: Ramosh XLM-R + exentai on Tamil script [fp32] | 54.5 | 55.6 | 57.7 | 54.5 | 61.2 |
| Ensemble: Ramosh XLM-R + IndicNER on Tamil script [fp32] | 54.5 | 55.6 | 57.7 | 54.5 | 61.2 |
| L1 + ensemble (Ramosh + exentai on Tamil) [fp32] | 54.5 | 55.6 | 57.7 | 54.5 | 61.2 |
| BINARY PuxAI PII-Binary-Filter [fp32] @0.5 | 50.0 | 50.0 | 50.0 | 50.0 | 50.0 |
| BINARY PuxAI PII-Binary-Filter [fp32] @0.05 | 50.0 | 50.0 | 50.0 | 50.0 | 50.0 |
| BINARY PuxAI PII-Binary-Filter [int8] @0.5 | 50.0 | 50.0 | 50.0 | 50.0 | 50.0 |
| BINARY PuxAI PII-Binary-Filter [int8] @0.05 | 50.0 | 50.0 | 50.0 | 50.0 | 50.0 |
| BINARY PuxAI Binary-Filter-Hard [fp32] @0.5 | 50.0 | 51.7 | 50.0 | 49.2 | 49.2 |
| BINARY PuxAI Binary-Filter-Hard [fp32] @0.05 | 50.0 | 50.0 | 50.0 | 50.0 | 50.0 |
| BINARY PuxAI Binary-Filter-Hard [int8] @0.5 | 50.0 | 50.0 | 50.0 | 50.0 | 50.0 |
| BINARY PuxAI Binary-Filter-Hard [int8] @0.05 | 50.0 | 50.0 | 50.0 | 50.0 | 50.0 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [fp32] @0.5 | n/a | 78.9 | 80.0 | 69.2 | 66.7 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [fp32] @0.05 | 71.4 | 50.9 | 53.6 | 49.0 | 40.0 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [int8] @0.5 | n/a | 72.2 | 66.7 | 57.6 | 83.3 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [int8] @0.05 | 50.0 | 50.0 | 50.8 | 53.7 | 49.0 |
| BINARY agentlans multilingual-e5-small [fp32] @0.5 | 96.7 | 96.4 | 87.1 | 79.3 | 96.0 |
| BINARY agentlans multilingual-e5-small [fp32] @0.05 | 96.7 | 93.5 | 87.9 | 76.7 | 88.9 |
| BINARY agentlans multilingual-e5-small [int8] @0.5 | 96.6 | 100.0 | 100.0 | 73.9 | 100.0 |
| BINARY agentlans multilingual-e5-small [int8] @0.05 | 96.7 | 100.0 | 100.0 | 77.8 | 100.0 |
| BINARY OWN e5-small fine-tune [fp32] @0.5 | 100.0 | 96.8 | 85.7 | 100.0 | 100.0 |
| BINARY OWN e5-small fine-tune [fp32] @0.05 | 100.0 | 96.8 | 83.3 | 93.8 | 96.7 |
| BINARY OWN e5-small fine-tune [int8] @0.5 | 100.0 | 96.8 | 85.3 | 96.8 | 96.4 |
| BINARY OWN e5-small fine-tune [int8] @0.05 | 100.0 | 96.8 | 85.7 | 93.8 | 96.4 |
| BINARY OWN XLM-R base fine-tune [fp32] @0.5 | 100.0 | 88.2 | 76.9 | 93.8 | 100.0 |
| BINARY OWN XLM-R base fine-tune [fp32] @0.05 | 100.0 | 88.2 | 76.9 | 90.9 | 100.0 |
| BINARY OWN XLM-R base fine-tune [onnx32] @0.5 | 100.0 | 88.2 | 76.9 | 93.8 | 100.0 |
| BINARY OWN XLM-R base fine-tune [onnx32] @0.05 | 100.0 | 88.2 | 76.9 | 90.9 | 100.0 |
| BINARY OWN XLM-R base fine-tune [int8] @0.5 | 100.0 | 90.9 | 85.7 | 93.8 | 100.0 |
| BINARY OWN XLM-R base fine-tune [int8] @0.05 | 100.0 | 90.9 | 85.7 | 93.8 | 100.0 |
| BINARY OWN LaBSE + logistic [fp32] @0.5 | 93.8 | 90.9 | 83.3 | 80.6 | 84.8 |
| BINARY OWN LaBSE + logistic [fp32] @0.05 | 78.9 | 83.3 | 76.9 | 78.9 | 75.0 |

### Span recall by language (%)

| System | en | si | ta | singlish | tanglish |
| --- | --- | --- | --- | --- | --- |
| Go layer 1 rules (regex only) | 57.1 | 47.4 | 50.0 | 42.1 | 55.0 |
| Ramosh99 mixcode XLM-R [fp32] | 98.4 | 98.2 | 98.3 | 100.0 | 100.0 |
| Ramosh99 mixcode XLM-R [onnx32] | 98.4 | 98.2 | 98.3 | 100.0 | 100.0 |
| Ramosh99 mixcode XLM-R [int8] | 98.4 | 94.7 | 90.0 | 98.2 | 95.0 |
| Ramosh99 mixcode XLM-R [int8pc] | 98.4 | 96.5 | 91.7 | 100.0 | 96.7 |
| exentai Tamil NER [fp32] | 20.6 | 0.0 | 20.0 | 22.8 | 11.7 |
| exentai Tamil NER [int8] | 22.2 | 0.0 | 21.7 | 24.6 | 11.7 |
| IndicNER (mirror) [fp32] | 22.2 | 0.0 | 21.7 | 22.8 | 15.0 |
| IndicNER (mirror) [int8] | 19.0 | 0.0 | 20.0 | 17.5 | 13.3 |
| MiniLM-L6 PII [fp32] | 69.8 | 24.6 | 16.7 | 57.9 | 41.7 |
| MiniLM-L6 PII [int8] | 60.3 | 26.3 | 16.7 | 54.4 | 35.0 |
| piiranha (reference, NC licence) [fp32] | 65.1 | 52.6 | 53.3 | 59.6 | 60.0 |
| GLiNER multi-pii-v1 [fp32] | 100.0 | 52.6 | 31.7 | 89.5 | 78.3 |
| GLiNER knowledgator pii-base [fp32] | 95.2 | 21.1 | 18.3 | 91.2 | 71.7 |
| GLiNER knowledgator pii-base [int8] | 92.1 | 26.3 | 20.0 | 80.7 | 61.7 |
| GLiNER nullpii (ONNX) [int8] | 98.4 | 29.8 | 40.0 | 75.4 | 73.3 |
| GLiNER2 fastino PII-multi [fp32] | 96.8 | 78.9 | 81.7 | 84.2 | 90.0 |
| L1 + Ramosh99 mixcode XLM-R [fp32] | 100.0 | 98.2 | 98.3 | 100.0 | 100.0 |
| L1 + Ramosh99 mixcode XLM-R [int8] | 100.0 | 94.7 | 91.7 | 98.2 | 96.7 |
| L1 + exentai Tamil NER [fp32] | 77.8 | 47.4 | 70.0 | 64.9 | 66.7 |
| L1 + exentai Tamil NER [int8] | 79.4 | 47.4 | 71.7 | 66.7 | 66.7 |
| L1 + IndicNER (mirror) [fp32] | 79.4 | 47.4 | 71.7 | 64.9 | 70.0 |
| L1 + IndicNER (mirror) [int8] | 76.2 | 47.4 | 70.0 | 59.6 | 68.3 |
| L1 + piiranha (reference, NC licence) [fp32] | 90.5 | 75.4 | 78.3 | 77.2 | 86.7 |
| L1 + GLiNER multi-pii-v1 [fp32] | 100.0 | 63.2 | 60.0 | 91.2 | 83.3 |
| L1 + GLiNER knowledgator pii-base [fp32] | 100.0 | 52.6 | 58.3 | 93.0 | 75.0 |
| L1 + GLiNER knowledgator pii-base [int8] | 100.0 | 50.9 | 56.7 | 89.5 | 80.0 |
| L1 + GLiNER nullpii (ONNX) [int8] | 100.0 | 56.1 | 63.3 | 86.0 | 83.3 |
| L1 + GLiNER2 fastino PII-multi [fp32] | 96.8 | 87.7 | 90.0 | 86.0 | 90.0 |
| Ensemble: Ramosh XLM-R + exentai on Tamil script [int8] | 98.4 | 94.7 | 96.7 | 98.2 | 96.7 |
| Ensemble: Ramosh XLM-R + IndicNER on Tamil script [int8] | 98.4 | 94.7 | 95.0 | 98.2 | 96.7 |
| L1 + ensemble (Ramosh + exentai on Tamil) [int8] | 100.0 | 94.7 | 98.3 | 98.2 | 98.3 |
| Ensemble: Ramosh XLM-R + exentai on Tamil script [fp32] | 98.4 | 98.2 | 98.3 | 100.0 | 100.0 |
| Ensemble: Ramosh XLM-R + IndicNER on Tamil script [fp32] | 98.4 | 98.2 | 98.3 | 100.0 | 100.0 |
| L1 + ensemble (Ramosh + exentai on Tamil) [fp32] | 100.0 | 98.2 | 98.3 | 100.0 | 100.0 |
| BINARY PuxAI PII-Binary-Filter [fp32] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI PII-Binary-Filter [fp32] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI PII-Binary-Filter [int8] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI PII-Binary-Filter [int8] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI Binary-Filter-Hard [fp32] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI Binary-Filter-Hard [fp32] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI Binary-Filter-Hard [int8] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI Binary-Filter-Hard [int8] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [fp32] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [fp32] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [int8] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [int8] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY agentlans multilingual-e5-small [fp32] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY agentlans multilingual-e5-small [fp32] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY agentlans multilingual-e5-small [int8] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY agentlans multilingual-e5-small [int8] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN e5-small fine-tune [fp32] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN e5-small fine-tune [fp32] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN e5-small fine-tune [int8] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN e5-small fine-tune [int8] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN XLM-R base fine-tune [fp32] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN XLM-R base fine-tune [fp32] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN XLM-R base fine-tune [onnx32] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN XLM-R base fine-tune [onnx32] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN XLM-R base fine-tune [int8] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN XLM-R base fine-tune [int8] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN LaBSE + logistic [fp32] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN LaBSE + logistic [fp32] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |

### Span precision by language (%)

| System | en | si | ta | singlish | tanglish |
| --- | --- | --- | --- | --- | --- |
| Go layer 1 rules (regex only) | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| Ramosh99 mixcode XLM-R [fp32] | 62.0 | 66.7 | 67.4 | 56.1 | 74.5 |
| Ramosh99 mixcode XLM-R [onnx32] | 62.0 | 66.7 | 67.4 | 56.1 | 74.5 |
| Ramosh99 mixcode XLM-R [int8] | 62.6 | 68.0 | 69.1 | 61.2 | 71.3 |
| Ramosh99 mixcode XLM-R [int8pc] | 63.9 | 64.8 | 67.6 | 63.8 | 69.2 |
| exentai Tamil NER [fp32] | 79.4 | 100.0 | 95.8 | 43.8 | 100.0 |
| exentai Tamil NER [int8] | 86.1 | 100.0 | 92.0 | 44.4 | 100.0 |
| IndicNER (mirror) [fp32] | 81.5 | 70.6 | 78.4 | 31.1 | 73.1 |
| IndicNER (mirror) [int8] | 81.4 | 33.3 | 77.9 | 35.9 | 77.8 |
| MiniLM-L6 PII [fp32] | 61.5 | 45.2 | 39.7 | 25.9 | 48.4 |
| MiniLM-L6 PII [int8] | 68.3 | 65.6 | 59.1 | 29.3 | 54.8 |
| piiranha (reference, NC licence) [fp32] | 93.4 | 91.7 | 93.4 | 77.6 | 98.4 |
| GLiNER multi-pii-v1 [fp32] | 98.4 | 82.9 | 89.3 | 88.5 | 96.4 |
| GLiNER knowledgator pii-base [fp32] | 84.5 | 80.0 | 78.6 | 39.7 | 93.5 |
| GLiNER knowledgator pii-base [int8] | 92.2 | 84.2 | 66.7 | 50.5 | 92.7 |
| GLiNER nullpii (ONNX) [int8] | 75.6 | 47.6 | 57.1 | 65.7 | 71.4 |
| GLiNER2 fastino PII-multi [fp32] | 96.9 | 100.0 | 96.3 | 94.5 | 96.6 |
| L1 + Ramosh99 mixcode XLM-R [fp32] | 71.5 | 74.0 | 75.2 | 64.1 | 80.9 |
| L1 + Ramosh99 mixcode XLM-R [int8] | 72.0 | 75.0 | 76.4 | 68.9 | 78.4 |
| L1 + exentai Tamil NER [fp32] | 90.0 | 100.0 | 98.1 | 59.1 | 100.0 |
| L1 + exentai Tamil NER [int8] | 93.1 | 100.0 | 96.4 | 58.3 | 100.0 |
| L1 + IndicNER (mirror) [fp32] | 88.1 | 88.6 | 83.5 | 39.9 | 79.4 |
| L1 + IndicNER (mirror) [int8] | 88.4 | 93.3 | 83.2 | 45.8 | 83.7 |
| L1 + piiranha (reference, NC licence) [fp32] | 95.5 | 94.3 | 95.6 | 82.6 | 98.9 |
| L1 + GLiNER multi-pii-v1 [fp32] | 99.0 | 89.7 | 94.8 | 91.8 | 97.7 |
| L1 + GLiNER knowledgator pii-base [fp32] | 89.7 | 92.9 | 93.2 | 49.0 | 96.2 |
| L1 + GLiNER knowledgator pii-base [int8] | 95.0 | 93.5 | 87.5 | 60.5 | 95.9 |
| L1 + GLiNER nullpii (ONNX) [int8] | 83.1 | 68.1 | 75.0 | 74.7 | 81.2 |
| L1 + GLiNER2 fastino PII-multi [fp32] | 98.0 | 100.0 | 97.6 | 96.2 | 97.8 |
| Ensemble: Ramosh XLM-R + exentai on Tamil script [int8] | 62.6 | 68.0 | 73.8 | 61.2 | 76.2 |
| Ensemble: Ramosh XLM-R + IndicNER on Tamil script [int8] | 62.6 | 68.0 | 73.4 | 61.2 | 74.3 |
| L1 + ensemble (Ramosh + exentai on Tamil) [int8] | 72.0 | 75.0 | 78.9 | 68.9 | 81.3 |
| Ensemble: Ramosh XLM-R + exentai on Tamil script [fp32] | 62.0 | 66.7 | 73.1 | 56.1 | 79.0 |
| Ensemble: Ramosh XLM-R + IndicNER on Tamil script [fp32] | 62.0 | 66.7 | 72.9 | 56.1 | 73.8 |
| L1 + ensemble (Ramosh + exentai on Tamil) [fp32] | 71.5 | 74.0 | 78.5 | 64.1 | 83.6 |
| BINARY PuxAI PII-Binary-Filter [fp32] @0.5 | n/a | n/a | n/a | n/a | n/a |
| BINARY PuxAI PII-Binary-Filter [fp32] @0.05 | n/a | n/a | n/a | n/a | n/a |
| BINARY PuxAI PII-Binary-Filter [int8] @0.5 | n/a | n/a | n/a | n/a | n/a |
| BINARY PuxAI PII-Binary-Filter [int8] @0.05 | n/a | n/a | n/a | n/a | n/a |
| BINARY PuxAI Binary-Filter-Hard [fp32] @0.5 | n/a | n/a | n/a | n/a | n/a |
| BINARY PuxAI Binary-Filter-Hard [fp32] @0.05 | n/a | n/a | n/a | n/a | n/a |
| BINARY PuxAI Binary-Filter-Hard [int8] @0.5 | n/a | n/a | n/a | n/a | n/a |
| BINARY PuxAI Binary-Filter-Hard [int8] @0.05 | n/a | n/a | n/a | n/a | n/a |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [fp32] @0.5 | n/a | n/a | n/a | n/a | n/a |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [fp32] @0.05 | n/a | n/a | n/a | n/a | n/a |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [int8] @0.5 | n/a | n/a | n/a | n/a | n/a |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [int8] @0.05 | n/a | n/a | n/a | n/a | n/a |
| BINARY agentlans multilingual-e5-small [fp32] @0.5 | n/a | n/a | n/a | n/a | n/a |
| BINARY agentlans multilingual-e5-small [fp32] @0.05 | n/a | n/a | n/a | n/a | n/a |
| BINARY agentlans multilingual-e5-small [int8] @0.5 | n/a | n/a | n/a | n/a | n/a |
| BINARY agentlans multilingual-e5-small [int8] @0.05 | n/a | n/a | n/a | n/a | n/a |
| BINARY OWN e5-small fine-tune [fp32] @0.5 | n/a | n/a | n/a | n/a | n/a |
| BINARY OWN e5-small fine-tune [fp32] @0.05 | n/a | n/a | n/a | n/a | n/a |
| BINARY OWN e5-small fine-tune [int8] @0.5 | n/a | n/a | n/a | n/a | n/a |
| BINARY OWN e5-small fine-tune [int8] @0.05 | n/a | n/a | n/a | n/a | n/a |
| BINARY OWN XLM-R base fine-tune [fp32] @0.5 | n/a | n/a | n/a | n/a | n/a |
| BINARY OWN XLM-R base fine-tune [fp32] @0.05 | n/a | n/a | n/a | n/a | n/a |
| BINARY OWN XLM-R base fine-tune [onnx32] @0.5 | n/a | n/a | n/a | n/a | n/a |
| BINARY OWN XLM-R base fine-tune [onnx32] @0.05 | n/a | n/a | n/a | n/a | n/a |
| BINARY OWN XLM-R base fine-tune [int8] @0.5 | n/a | n/a | n/a | n/a | n/a |
| BINARY OWN XLM-R base fine-tune [int8] @0.05 | n/a | n/a | n/a | n/a | n/a |
| BINARY OWN LaBSE + logistic [fp32] @0.5 | n/a | n/a | n/a | n/a | n/a |
| BINARY OWN LaBSE + logistic [fp32] @0.05 | n/a | n/a | n/a | n/a | n/a |

### Span recall by entity type, all languages (%)

| System | PERSON | ADDRESS | DOB | NIC | PHONE | PASSPORT | TIN | BANK | EXAM | VEHICLE |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Go layer 1 rules (regex only) | 0.0 | 0.0 | 0.0 | 100.0 | 100.0 | 100.0 | 40.0 | 100.0 | 90.0 | 100.0 |
| Ramosh99 mixcode XLM-R [fp32] | 98.7 | 96.7 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 93.3 |
| Ramosh99 mixcode XLM-R [onnx32] | 98.7 | 96.7 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 93.3 |
| Ramosh99 mixcode XLM-R [int8] | 86.7 | 96.7 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 96.7 | 86.7 |
| Ramosh99 mixcode XLM-R [int8pc] | 90.7 | 96.7 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 96.7 | 93.3 |
| exentai Tamil NER [fp32] | 60.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| exentai Tamil NER [int8] | 64.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| IndicNER (mirror) [fp32] | 65.3 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| IndicNER (mirror) [int8] | 56.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| MiniLM-L6 PII [fp32] | 48.0 | 40.0 | 86.7 | 17.9 | 84.8 | 0.0 | 0.0 | 80.0 | 13.3 | 6.7 |
| MiniLM-L6 PII [int8] | 45.3 | 40.0 | 86.7 | 12.8 | 69.7 | 0.0 | 0.0 | 80.0 | 10.0 | 0.0 |
| piiranha (reference, NC licence) [fp32] | 76.0 | 0.0 | 90.0 | 97.4 | 54.5 | 0.0 | 80.0 | 100.0 | 20.0 | 0.0 |
| GLiNER multi-pii-v1 [fp32] | 56.0 | 33.3 | 80.0 | 69.2 | 100.0 | 80.0 | 93.3 | 93.3 | 80.0 | 66.7 |
| GLiNER knowledgator pii-base [fp32] | 49.3 | 36.7 | 83.3 | 59.0 | 93.9 | 66.7 | 13.3 | 60.0 | 60.0 | 80.0 |
| GLiNER knowledgator pii-base [int8] | 49.3 | 33.3 | 80.0 | 56.4 | 69.7 | 60.0 | 33.3 | 73.3 | 63.3 | 53.3 |
| GLiNER nullpii (ONNX) [int8] | 53.3 | 30.0 | 93.3 | 71.8 | 100.0 | 66.7 | 73.3 | 73.3 | 43.3 | 46.7 |
| GLiNER2 fastino PII-multi [fp32] | 92.0 | 23.3 | 100.0 | 94.9 | 100.0 | 80.0 | 100.0 | 100.0 | 86.7 | 86.7 |
| L1 + Ramosh99 mixcode XLM-R [fp32] | 98.7 | 96.7 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| L1 + Ramosh99 mixcode XLM-R [int8] | 86.7 | 96.7 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| L1 + exentai Tamil NER [fp32] | 60.0 | 0.0 | 0.0 | 100.0 | 100.0 | 100.0 | 40.0 | 100.0 | 90.0 | 100.0 |
| L1 + exentai Tamil NER [int8] | 64.0 | 0.0 | 0.0 | 100.0 | 100.0 | 100.0 | 40.0 | 100.0 | 90.0 | 100.0 |
| L1 + IndicNER (mirror) [fp32] | 65.3 | 0.0 | 0.0 | 100.0 | 100.0 | 100.0 | 40.0 | 100.0 | 90.0 | 100.0 |
| L1 + IndicNER (mirror) [int8] | 56.0 | 0.0 | 0.0 | 100.0 | 100.0 | 100.0 | 40.0 | 100.0 | 90.0 | 100.0 |
| L1 + piiranha (reference, NC licence) [fp32] | 76.0 | 0.0 | 90.0 | 100.0 | 100.0 | 100.0 | 80.0 | 100.0 | 100.0 | 100.0 |
| L1 + GLiNER multi-pii-v1 [fp32] | 56.0 | 33.3 | 80.0 | 100.0 | 100.0 | 100.0 | 93.3 | 100.0 | 100.0 | 100.0 |
| L1 + GLiNER knowledgator pii-base [fp32] | 49.3 | 36.7 | 83.3 | 100.0 | 100.0 | 100.0 | 40.0 | 100.0 | 100.0 | 100.0 |
| L1 + GLiNER knowledgator pii-base [int8] | 49.3 | 33.3 | 80.0 | 100.0 | 100.0 | 100.0 | 46.7 | 100.0 | 100.0 | 100.0 |
| L1 + GLiNER nullpii (ONNX) [int8] | 53.3 | 30.0 | 93.3 | 100.0 | 100.0 | 100.0 | 73.3 | 100.0 | 90.0 | 100.0 |
| L1 + GLiNER2 fastino PII-multi [fp32] | 92.0 | 23.3 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| Ensemble: Ramosh XLM-R + exentai on Tamil script [int8] | 93.3 | 96.7 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 96.7 | 86.7 |
| Ensemble: Ramosh XLM-R + IndicNER on Tamil script [int8] | 92.0 | 96.7 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 96.7 | 86.7 |
| L1 + ensemble (Ramosh + exentai on Tamil) [int8] | 93.3 | 96.7 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| Ensemble: Ramosh XLM-R + exentai on Tamil script [fp32] | 98.7 | 96.7 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 93.3 |
| Ensemble: Ramosh XLM-R + IndicNER on Tamil script [fp32] | 98.7 | 96.7 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 93.3 |
| L1 + ensemble (Ramosh + exentai on Tamil) [fp32] | 98.7 | 96.7 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 | 100.0 |
| BINARY PuxAI PII-Binary-Filter [fp32] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI PII-Binary-Filter [fp32] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI PII-Binary-Filter [int8] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI PII-Binary-Filter [int8] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI Binary-Filter-Hard [fp32] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI Binary-Filter-Hard [fp32] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI Binary-Filter-Hard [int8] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI Binary-Filter-Hard [int8] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [fp32] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [fp32] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [int8] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY PuxAI Binary-Filter-Extreme-Recall-Fix [int8] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY agentlans multilingual-e5-small [fp32] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY agentlans multilingual-e5-small [fp32] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY agentlans multilingual-e5-small [int8] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY agentlans multilingual-e5-small [int8] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN e5-small fine-tune [fp32] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN e5-small fine-tune [fp32] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN e5-small fine-tune [int8] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN e5-small fine-tune [int8] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN XLM-R base fine-tune [fp32] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN XLM-R base fine-tune [fp32] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN XLM-R base fine-tune [onnx32] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN XLM-R base fine-tune [onnx32] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN XLM-R base fine-tune [int8] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN XLM-R base fine-tune [int8] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN LaBSE + logistic [fp32] @0.5 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |
| BINARY OWN LaBSE + logistic [fp32] @0.05 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 |

### Gate then extractor: leaked items by language (gold sensitive items not masked in the end / total)

| Pipeline | Clean msgs flagged (of 150) | en | si | ta | singlish | tanglish | all | p95 ms (gate + extractor) |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| PIPE gate own_xlmr [int8] @0.05 -> ramosh_xlmr [int8] | 10/150 | 0 gate, 1 total of 63 | 0 gate, 3 total of 57 | 0 gate, 6 total of 60 | 0 gate, 1 total of 57 | 0 gate, 3 total of 60 | 0 gate, 14 total of 297 | 17 |
| PIPE gate own_xlmr [int8] @0.05 -> ensemble [int8] | 10/150 | 0 gate, 1 total of 63 | 0 gate, 3 total of 57 | 0 gate, 2 total of 60 | 0 gate, 1 total of 57 | 0 gate, 2 total of 60 | 0 gate, 9 total of 297 | 27 |
| PIPE gate own_xlmr [int8] @0.05 -> ensemble + ungated L1 [int8] | 10/150 | 0 gate, 0 total of 63 | 0 gate, 3 total of 57 | 0 gate, 1 total of 60 | 0 gate, 1 total of 57 | 0 gate, 1 total of 60 | 0 gate, 6 total of 297 | 27 |
| PIPE gate own_xlmr [int8] @0.05 -> GLiNER multi-pii | 10/150 | 0 gate, 0 total of 63 | 0 gate, 27 total of 57 | 0 gate, 41 total of 60 | 0 gate, 6 total of 57 | 0 gate, 13 total of 60 | 0 gate, 87 total of 297 | 174 |
| PIPE gate own_e5s [int8] @0.05 -> ramosh_xlmr [int8] | 9/150 | 0 gate, 1 total of 63 | 0 gate, 3 total of 57 | 0 gate, 6 total of 60 | 0 gate, 1 total of 57 | 6 gate, 9 total of 60 | 6 gate, 20 total of 297 | 13 |
| PIPE gate own_e5s [int8] @0.05 -> ensemble [int8] | 9/150 | 0 gate, 1 total of 63 | 0 gate, 3 total of 57 | 0 gate, 2 total of 60 | 0 gate, 1 total of 57 | 6 gate, 8 total of 60 | 6 gate, 15 total of 297 | 23 |
| PIPE gate own_e5s [int8] @0.05 -> ensemble + ungated L1 [int8] | 9/150 | 0 gate, 0 total of 63 | 0 gate, 3 total of 57 | 0 gate, 1 total of 60 | 0 gate, 1 total of 57 | 0 gate, 4 total of 60 | 0 gate, 9 total of 297 | 23 |
| PIPE gate own_e5s [int8] @0.05 -> GLiNER multi-pii | 9/150 | 0 gate, 0 total of 63 | 0 gate, 27 total of 57 | 0 gate, 41 total of 60 | 0 gate, 6 total of 57 | 6 gate, 19 total of 60 | 6 gate, 93 total of 297 | 170 |
| PIPE gate own_xlmr [fp32] @0.05 -> ramosh_xlmr [fp32] | 16/150 | 0 gate, 1 total of 63 | 0 gate, 1 total of 57 | 0 gate, 1 total of 60 | 0 gate, 0 total of 57 | 0 gate, 0 total of 60 | 0 gate, 3 total of 297 | 82 |
| PIPE gate own_xlmr [fp32] @0.05 -> ensemble [fp32] | 16/150 | 0 gate, 1 total of 63 | 0 gate, 1 total of 57 | 0 gate, 1 total of 60 | 0 gate, 0 total of 57 | 0 gate, 0 total of 60 | 0 gate, 3 total of 297 | 120 |
| PIPE gate own_xlmr [fp32] @0.05 -> ensemble + ungated L1 [fp32] | 16/150 | 0 gate, 0 total of 63 | 0 gate, 1 total of 57 | 0 gate, 1 total of 60 | 0 gate, 0 total of 57 | 0 gate, 0 total of 60 | 0 gate, 2 total of 297 | 120 |
| PIPE gate own_xlmr [fp32] @0.05 -> GLiNER multi-pii | 16/150 | 0 gate, 0 total of 63 | 0 gate, 27 total of 57 | 0 gate, 41 total of 60 | 0 gate, 6 total of 57 | 0 gate, 13 total of 60 | 0 gate, 87 total of 297 | 207 |
| PIPE gate own_e5s [fp32] @0.05 -> ramosh_xlmr [fp32] | 10/150 | 0 gate, 1 total of 63 | 0 gate, 1 total of 57 | 0 gate, 1 total of 60 | 0 gate, 0 total of 57 | 2 gate, 2 total of 60 | 2 gate, 5 total of 297 | 50 |
| PIPE gate own_e5s [fp32] @0.05 -> ensemble [fp32] | 10/150 | 0 gate, 1 total of 63 | 0 gate, 1 total of 57 | 0 gate, 1 total of 60 | 0 gate, 0 total of 57 | 2 gate, 2 total of 60 | 2 gate, 5 total of 297 | 89 |
| PIPE gate own_e5s [fp32] @0.05 -> ensemble + ungated L1 [fp32] | 10/150 | 0 gate, 0 total of 63 | 0 gate, 1 total of 57 | 0 gate, 1 total of 60 | 0 gate, 0 total of 57 | 0 gate, 1 total of 60 | 0 gate, 3 total of 297 | 89 |
| PIPE gate own_e5s [fp32] @0.05 -> GLiNER multi-pii | 10/150 | 0 gate, 0 total of 63 | 0 gate, 27 total of 57 | 0 gate, 41 total of 60 | 0 gate, 6 total of 57 | 2 gate, 15 total of 60 | 2 gate, 89 total of 297 | 176 |
