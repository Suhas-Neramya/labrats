#!/bin/sh
# Re-measure latency with 3 passes (per-message minimum) because the host is shared and noisy. Overwrites the preds files.
cd "$(dirname "$0")"
j() { k=$1; m=$2; mode=$3; n=$4; ./dock.sh python run_model.py --kind $k --model $m --mode $mode --name $n --passes 3 > logs/lat_${n}_$mode.log 2>&1 || echo "FAILED $n $mode"; echo "done $n $mode"; }
for mode in fp32 onnx32 int8; do j tokcls Ramosh99/mixcode_pii_detector_v3 $mode ramosh_xlmr; done
for mode in fp32 onnx32 int8; do j seqcls /models/xlmr $mode own_xlmr; done
for mode in fp32 int8; do j seqcls /models/e5s $mode own_e5s; j tokcls exentai/SriLankan_Tamil_NER $mode exentai_tamil; j tokcls livinNector/IndicNER $mode indicner; done
j embedlr /models/labse_lr fp32 own_labse_lr
j gliner urchade/gliner_multi_pii-v1 fp32 gliner_multi_pii
j gliner2 fastino/gliner2-privacy-filter-PII-multi fp32 gliner2_fastino
j tokcls iiiorg/piiranha-v1-detect-personal-information fp32 piiranha_ref
j gliner knowledgator/gliner-pii-base-v1.0 fp32 gliner_knowledgator
j gliner knowledgator/gliner-pii-base-v1.0 int8 gliner_knowledgator
j gliner lBroth/nullpii int8 gliner_nullpii
j tokcls Negative-Star-Innovators/MiniLM-L6-finetuned-pii-detection fp32 minilm_pii
j tokcls Negative-Star-Innovators/MiniLM-L6-finetuned-pii-detection int8 minilm_pii
for b in PuxAI/PII-Binary-Filter PuxAI/PII-Binary-Filter-Hard-gretel-pii-ready agentlans/multilingual-e5-small-pii-detector; do j seqcls $b fp32 $(basename $b); j seqcls $b int8 $(basename $b); done
echo LATDONE
