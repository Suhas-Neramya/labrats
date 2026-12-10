#!/bin/sh
# Second pass for the int8 rows: export + quantise once (cached in a volume), then measure in a fresh process so RSS excludes the export.
cd "$(dirname "$0")"
j() { k=$1; m=$2; n=$3; ./dock.sh python run_model.py --kind $k --model $m --mode int8 --name $n --export-only > /dev/null 2>&1; ./dock.sh python run_model.py --kind $k --model $m --mode int8 --name $n > logs/clean_$n.log 2>&1 || echo "FAILED $n"; echo "done $n"; }
j tokcls Ramosh99/mixcode_pii_detector_v3 ramosh_xlmr
j tokcls exentai/SriLankan_Tamil_NER exentai_tamil
j tokcls livinNector/IndicNER indicner
j tokcls Negative-Star-Innovators/MiniLM-L6-finetuned-pii-detection minilm_pii
j seqcls PuxAI/PII-Binary-Filter PII-Binary-Filter
j seqcls PuxAI/PII-Binary-Filter-Hard-gretel-pii-ready PII-Binary-Filter-Hard-gretel-pii-ready
j seqcls PuxAI/PII-Binary-Filter-Extreme-Recall-Fix PII-Binary-Filter-Extreme-Recall-Fix
j seqcls agentlans/multilingual-e5-small-pii-detector multilingual-e5-small-pii-detector
j seqcls /models/e5s own_e5s
j seqcls /models/xlmr own_xlmr
echo CLEANDONE
